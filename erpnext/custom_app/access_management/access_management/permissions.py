"""Row-level permissions for Access Request.

Role permissions alone cannot express "an approver sees only assigned
requests". The query condition below is applied to list views, reports and
link queries; ``has_permission`` protects direct document access.
"""

from __future__ import annotations

import frappe

ADMIN_ROLES = {"Access Admin", "System Manager", "Administrator"}
APPROVER_ROLES = {"Access Approver", "Access Admin", "System Manager", "Administrator"}
REQUESTER_ROLES = {"Access Requester", "Access Approver", "Access Admin", "System Manager"}


def _roles(user: str | None) -> set[str]:
    if not user or user == "Guest":
        return set()
    return set(frappe.get_roles(user))


def access_request_query(user: str | None) -> str:
    if not user or user == "Guest":
        return "1=0"
    roles = _roles(user)
    if roles & ADMIN_ROLES:
        return ""
    escaped = frappe.db.escape(user)
    if roles & {"Access Approver"}:
        return (
            f"(`tabAccess Request`.`approver` = {escaped} "
            f"OR `tabAccess Request`.`requester` = {escaped} "
            f"OR `tabAccess Request`.`owner` = {escaped})"
        )
    if roles & {"Access Requester"}:
        return (
            f"(`tabAccess Request`.`requester` = {escaped} "
            f"OR `tabAccess Request`.`owner` = {escaped})"
        )
    if "Access Integration" in roles:
        # The integration account is a service identity; API methods still
        # authorise every operation explicitly.
        return "1=1"
    return "1=0"


def access_request_has_permission(
    doc,
    ptype: str | None = None,
    user: str | None = None,
    **kwargs,
):
    user = user or frappe.session.user
    if not user or user == "Guest":
        return False
    roles = _roles(user)
    ptype = (ptype or "read").lower()

    if roles & ADMIN_ROLES:
        return True
    if "Access Integration" in roles:
        return ptype in {"read", "report", "export", "print"}

    is_requester = user in {doc.requester, doc.owner}
    is_approver = user == doc.approver

    if ptype == "read":
        return is_requester or is_approver
    if ptype == "create":
        return bool(roles & REQUESTER_ROLES)
    if ptype in {"write", "delete"}:
        return is_requester and doc.status == "Draft"
    if ptype in {"submit", "cancel", "amend"}:
        # The DocType is not submittable. Decisions are made by server method.
        return False
    if ptype in {"report", "export", "print", "email", "share"}:
        return is_requester or is_approver
    return False
