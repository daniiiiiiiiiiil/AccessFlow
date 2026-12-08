"""Access Request controller.

The DocType is deliberately NOT submittable. The lifecycle is a small,
server-enforced state machine:

    Draft -> Pending -> Approved | Rejected

A status change is allowed only when the caller explicitly raises one of the
flags below. This is what prevents an ordinary Desk user from editing the
status field or bypassing ``decide_access_request``.

Frappe Workflow is intentionally not enabled as a second authority: approval
arrives from Telegram and must pass the same server checks every time.
"""

from __future__ import annotations

import json
from typing import Any

import frappe
from frappe import _
from frappe.model.document import Document
from frappe.model.naming import make_autoname
from frappe.utils import add_days, getdate, now_datetime, strip

VALID_STATUSES = {"Draft", "Pending", "Approved", "Rejected"}
FINAL_STATUSES = {"Approved", "Rejected"}
MAX_REASON_LENGTH = 2000
MAX_COMMENT_LENGTH = 500


class AccessRequest(Document):
    def before_insert(self) -> None:
        # Request ID is the public, immutable identifier. With
        # autoname="field:request_id" Frappe derives the document name from
        # this value immediately after before_insert.
        if self.name and not self.request_id:
            self.request_id = self.name
        if not self.request_id:
            self.request_id = make_autoname("AR-.YYYY.-.#####")
        if not self.name:
            self.name = self.request_id
        self.created_at = self.created_at or now_datetime()
        if not self.requester:
            self.requester = frappe.session.user
        if not self.status:
            self.status = "Draft"

        if self.status == "Pending" and not (
            self.flags.get("access_submit") or self.flags.get("access_bootstrap")
        ):
            frappe.throw(
                _("A new request must be created as Draft and submitted explicitly."),
                frappe.PermissionError,
            )
        if self.status not in VALID_STATUSES:
            frappe.throw(_("Unknown status: {0}").format(self.status))
        if self.status in FINAL_STATUSES:
            frappe.throw(
                _("A new request cannot be created as {0}.").format(self.status),
                frappe.PermissionError,
            )

        self._fill_derived_fields()
        self._add_history(
            action="Submitted for approval" if self.status == "Pending" else "Created as draft",
            actor=frappe.session.user,
            source="API" if self.flags.get("access_api") else "ERPNext",
        )

    def validate(self) -> None:
        self.request_id = self.request_id or self.name
        if self.request_id != self.name:
            frappe.throw(_("Request ID is immutable and must equal the document name."))
        if self.status not in VALID_STATUSES:
            frappe.throw(_("Unknown status: {0}").format(self.status))

        self._guard_transition()
        # Operational updates (notification sent, decision) must remain
        # possible even if a linked user/service was disabled after creation.
        if self.flags.get("access_decision") or self.flags.get("access_notification"):
            return
        self._fill_derived_fields()
        self._validate_business_rules()

    # ------------------------------------------------------------------
    # guards and validation
    # ------------------------------------------------------------------
    def _guard_transition(self) -> None:
        if self.is_new():
            return
        old = self.get_doc_before_save()
        if not old:
            return
        if old.status == self.status:
            return
        allowed = (
            self.flags.get("access_submit")
            or self.flags.get("access_decision")
            or self.flags.get("access_bootstrap")
        )
        if not allowed:
            frappe.throw(
                _("Status can only be changed by the approval workflow."),
                frappe.PermissionError,
            )
        if old.status in FINAL_STATUSES:
            frappe.throw(_("A final decision cannot be changed."), frappe.ValidationError)

    def _validate_business_rules(self) -> None:
        if not self.employee or not frappe.db.exists("User", self.employee):
            frappe.throw(_("Employee is required and must be an existing user."))
        if not self.requester or not frappe.db.exists("User", self.requester):
            frappe.throw(_("Requester is required and must be an existing user."))
        if not self.approver or not frappe.db.exists("User", self.approver):
            frappe.throw(_("Approver is required and must be an existing user."))
        if self.requester == self.approver:
            frappe.throw(_("A requester cannot approve their own request."))
        if self.employee != self.requester:
            # Managers may request access for a team member; this is allowed,
            # but both accounts must be enabled.
            pass

        for fieldname in ("employee", "requester", "approver"):
            enabled = frappe.db.get_value("User", getattr(self, fieldname), "enabled")
            if not enabled:
                frappe.throw(_("User {0} is disabled.").format(getattr(self, fieldname)))

        if not frappe.db.get_value("User", self.approver, "enabled"):
            frappe.throw(_("Approver is disabled."))
        approver_roles = set(frappe.get_roles(self.approver))
        if not ({"Access Approver", "Access Admin", "System Manager"} & approver_roles):
            frappe.throw(
                _("Approver {0} does not have the Access Approver role.").format(self.approver)
            )

        reason = strip(self.reason or "")
        if len(reason) < 5:
            frappe.throw(_("Reason must contain at least 5 characters."))
        if len(reason) > MAX_REASON_LENGTH:
            frappe.throw(_("Reason is too long (maximum {0} characters).").format(MAX_REASON_LENGTH))
        self.reason = reason

        if not self.services:
            frappe.throw(_("At least one service is required."))
        seen: set[str] = set()
        for row in self.services:
            if not row.service:
                frappe.throw(_("Every service row must reference a service."))
            if row.service in seen:
                frappe.throw(_("Service {0} is listed more than once.").format(row.service))
            seen.add(row.service)
            active = frappe.db.get_value("Access Service", row.service, "is_active")
            if not active:
                frappe.throw(_("Service {0} is not active.").format(row.service))

        start = getdate(self.start_date)
        end = getdate(self.end_date)
        if end < start:
            frappe.throw(_("End date cannot be earlier than start date."))
        today = getdate(now_datetime())
        if start < add_days(today, -365):
            frappe.throw(_("Start date cannot be more than one year in the past."))
        if start > add_days(today, 730):
            frappe.throw(_("Start date cannot be more than two years in the future."))
        if getdate(self.end_date) > add_days(today, 1095):
            frappe.throw(_("End date cannot be more than three years in the future."))

    def _fill_derived_fields(self) -> None:
        if self.employee:
            self.employee_name = frappe.db.get_value("User", self.employee, "full_name") or self.employee
        if self.requester:
            self.requester_name = (
                frappe.db.get_value("User", self.requester, "full_name") or self.requester
            )
        if self.approver:
            self.approver_name = frappe.db.get_value("User", self.approver, "full_name") or self.approver
            telegram = frappe.db.get_value(
                "User", self.approver, ["telegram_user_id", "telegram_chat_id"], as_dict=True
            )
            if telegram:
                self.approver_telegram_id = telegram.get("telegram_user_id")
                if not self.telegram_chat_id:
                    self.telegram_chat_id = telegram.get("telegram_chat_id")

    # ------------------------------------------------------------------
    # history helpers
    # ------------------------------------------------------------------
    def add_history(
        self,
        action: str,
        actor: str | None = None,
        source: str = "ERPNext",
        comment: str | None = None,
        details: dict[str, Any] | None = None,
    ) -> None:
        self._add_history(action=action, actor=actor, source=source, comment=comment, details=details)

    def _add_history(
        self,
        action: str,
        actor: str | None = None,
        source: str = "ERPNext",
        comment: str | None = None,
        details: dict[str, Any] | None = None,
    ) -> None:
        self.append(
            "history",
            {
                "timestamp": now_datetime(),
                "action": action,
                "actor": actor or frappe.session.user,
                "source": source,
                "comment": (comment or "")[:MAX_COMMENT_LENGTH] or None,
                "details": json.dumps(details, ensure_ascii=False, default=str) if details else None,
            },
        )
