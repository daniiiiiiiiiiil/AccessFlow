"""Server-side API for the Access Request lifecycle.

Only two surfaces are exposed:

* ``create_access_request`` / ``submit_access_request`` — create a Pending
  request in ERPNext (the source of truth).
* ``decide_access_request`` — the single write path for an approval decision.
  It is idempotent, locks the row, re-checks the approver and Telegram identity
  and refuses to change a final status.

All methods are protected by a shared integration token and by the caller's
ERPNext role. The token is stored in site config, never in source code.
"""

from __future__ import annotations

import hashlib
import hmac
import json
from typing import Any

import frappe
from frappe import _
from frappe.utils import add_to_date, cint, get_datetime, now_datetime, strip, validate_email_address

MAX_COMMENT = 500
MAX_SERVICES = 20
INTEGRATION_ROLE = "Access Integration"
ACCESSFLOW_ROLES = {"Access Requester", "Access Approver", "Access Admin"}
MIN_PASSWORD_LENGTH = 8


# ---------------------------------------------------------------------------
# small helpers
# ---------------------------------------------------------------------------
def _fail(code: str, message: str, http_status: int = 400, **extra: Any) -> dict:
    frappe.local.response["http_status_code"] = http_status
    payload = {"success": False, "code": code, "message": message}
    payload.update(extra)
    return payload


def _ok(**data: Any) -> dict:
    payload = {"success": True}
    payload.update(data)
    return payload


def _request_header(name: str) -> str:
    try:
        return (frappe.get_request_header(name) or "").strip()
    except Exception:
        return ""


def _require_integration() -> dict | None:
    roles = set(frappe.get_roles(frappe.session.user))
    if INTEGRATION_ROLE not in roles:
        return _fail(
            "FORBIDDEN",
            "This endpoint is available only to the Access Integration service account.",
            403,
        )
    expected = (frappe.conf.get("access_integration_token") or "").strip()
    received = _request_header("X-Access-Integration-Token")
    if not expected or not received or not hmac.compare_digest(expected, received):
        return _fail("FORBIDDEN", "Invalid integration token.", 403)
    return None


def _lock_name(request_id: str) -> str | None:
    rows = frappe.db.sql(
        "select name from `tabAccess Request` where name = %s for update",
        (request_id,),
    )
    return rows[0][0] if rows else None


def _serialize(doc) -> dict:
    services = [
        {"code": row.service, "name": frappe.db.get_value("Access Service", row.service, "service_name")}
        for row in doc.services
    ]
    return {
        "request_id": doc.name,
        "employee": doc.employee,
        "employee_name": doc.employee_name,
        "requester": doc.requester,
        "requester_name": doc.requester_name,
        "approver": doc.approver,
        "approver_name": doc.approver_name,
        "services": services,
        "reason": doc.reason,
        "start_date": str(doc.start_date or ""),
        "end_date": str(doc.end_date or ""),
        "status": doc.status,
        "created_at": str(doc.created_at or ""),
        "approved_at": str(doc.approved_at or ""),
        "rejected_at": str(doc.rejected_at or ""),
        "decision_comment": doc.decision_comment,
        "decision_by": doc.decision_by,
        "decision_source": doc.decision_source,
        "telegram_user_id": doc.telegram_user_id,
        "telegram_message_id": doc.telegram_message_id,
        "telegram_chat_id": doc.telegram_chat_id,
        "approver_telegram_id": doc.approver_telegram_id,
        "notification_sent_at": str(doc.notification_sent_at or ""),
        "modified": str(doc.modified or ""),
        "telegram_linked": bool(doc.approver_telegram_id),
        "history": [
            {
                "timestamp": str(row.timestamp or ""),
                "action": row.action,
                "actor": row.actor,
                "source": row.source,
                "comment": row.comment,
            }
            for row in (doc.history or [])
        ],
    }


def _normalise_services(services: Any) -> list[str]:
    if isinstance(services, str):
        try:
            services = json.loads(services)
        except Exception:
            services = [services]
    if not isinstance(services, (list, tuple)):
        return []
    result: list[str] = []
    for row in services:
        if isinstance(row, dict):
            value = row.get("service") or row.get("code")
        else:
            value = row
        value = strip(str(value or ""))
        if value and value not in result:
            result.append(value)
    return result[:MAX_SERVICES]


def _get_request(request_id: str):
    if not request_id or not frappe.db.exists("Access Request", request_id):
        return None
    return frappe.get_doc("Access Request", request_id)


# ---------------------------------------------------------------------------
# create / submit
# ---------------------------------------------------------------------------
@frappe.whitelist(methods=["POST"])
def create_access_request(
    employee: str,
    requester: str,
    approver: str,
    services: Any,
    reason: str,
    start_date: str,
    end_date: str,
    idempotency_key: str = "",
) -> dict:
    """Create a Pending request on behalf of a verified ERPNext user.

    ``idempotency_key`` closes the network-timeout gap: if the HTTP response
    was lost but the document was created, a retry with the same key returns
    the original request instead of creating a second one.
    """
    denied = _require_integration()
    if denied:
        return denied

    idempotency_key = strip(str(idempotency_key or ""))
    if idempotency_key:
        existing = frappe.db.get_value(
            "Access Request", {"client_idempotency_key": idempotency_key}, "name"
        )
        if existing:
            doc = frappe.get_doc("Access Request", existing)
            return _ok(
                request=_serialize(doc),
                telegram_linked=bool(doc.approver_telegram_id),
                idempotent_replay=True,
            )

    service_codes = _normalise_services(services)
    if not service_codes:
        return _fail("VALIDATION", "At least one service is required.", 422)

    try:
        doc = frappe.get_doc(
            {
                "doctype": "Access Request",
                "employee": strip(employee),
                "requester": strip(requester),
                "approver": strip(approver),
                "services": [{"service": code} for code in service_codes],
                "reason": strip(reason),
                "start_date": start_date,
                "end_date": end_date,
                "status": "Pending",
                "created_at": now_datetime(),
                "client_idempotency_key": idempotency_key or None,
            }
        )
        doc.flags.access_submit = True
        doc.flags.access_api = True
        doc.insert(ignore_permissions=True)
        frappe.db.commit()
    except frappe.ValidationError as exc:
        frappe.db.rollback()
        if idempotency_key:
            existing = frappe.db.get_value(
                "Access Request", {"client_idempotency_key": idempotency_key}, "name"
            )
            if existing:
                doc = frappe.get_doc("Access Request", existing)
                return _ok(
                    request=_serialize(doc),
                    telegram_linked=bool(doc.approver_telegram_id),
                    idempotent_replay=True,
                )
        return _fail("VALIDATION", str(exc), 422)
    except frappe.PermissionError as exc:
        frappe.db.rollback()
        return _fail("FORBIDDEN", str(exc), 403)

    return _ok(
        request=_serialize(doc),
        telegram_linked=bool(doc.approver_telegram_id),
        idempotent_replay=False,
    )


@frappe.whitelist(methods=["POST"])
def submit_access_request(request_id: str) -> dict:
    """Desk/API action for a requester: Draft -> Pending.

    This is intentionally available to a normal session user as well, so a
    request can be created in the ERPNext Desk and submitted from there. The
    controller still guards the transition.
    """
    doc = _get_request(request_id)
    if not doc:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    if doc.status != "Draft":
        return _fail("INVALID_STATE", "Only a Draft request can be submitted.", 409)
    if frappe.session.user not in {doc.requester, doc.owner} and not (
        set(frappe.get_roles(frappe.session.user))
        & {"Access Admin", "System Manager", "Administrator"}
    ):
        return _fail("FORBIDDEN", "Only the requester can submit this request.", 403)

    doc.status = "Pending"
    doc.flags.access_submit = True
    doc.add_history("Submitted for approval", actor=frappe.session.user, source="ERPNext")
    doc.save()
    frappe.db.commit()
    return _ok(request=_serialize(doc))


# ---------------------------------------------------------------------------
# notification claim (defence against duplicate webhooks)
# ---------------------------------------------------------------------------
@frappe.whitelist(methods=["POST"])
def claim_access_request_notification(
    request_id: str,
    claim_id: str,
    ttl_seconds: int = 300,
) -> dict:
    denied = _require_integration()
    if denied:
        return denied
    if not claim_id:
        return _fail("VALIDATION", "claim_id is required.", 422)

    name = _lock_name(request_id)
    if not name:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    doc = frappe.get_doc("Access Request", name)
    if doc.status != "Pending":
        return _ok(claimed=False, reason="NOT_PENDING", status=doc.status)
    if doc.notification_sent_at:
        return _ok(
            claimed=False,
            reason="ALREADY_SENT",
            status=doc.status,
            telegram_message_id=doc.telegram_message_id,
        )
    if not doc.approver_telegram_id:
        return _ok(claimed=False, reason="NO_TELEGRAM", status=doc.status)

    ttl = max(30, min(cint(ttl_seconds) or 300, 900))
    claimed_at = get_datetime(doc.notification_claimed_at) if doc.notification_claimed_at else None
    if claimed_at and doc.notification_claim_id != claim_id:
        if (now_datetime() - claimed_at).total_seconds() < ttl:
            return _ok(claimed=False, reason="IN_PROGRESS", status=doc.status)
    if doc.notification_claim_id == claim_id and claimed_at:
        return _ok(
            claimed=True,
            request_id=doc.name,
            approver_telegram_id=doc.approver_telegram_id,
            chat_id=doc.telegram_chat_id or doc.approver_telegram_id,
        )

    frappe.db.set_value(
        "Access Request",
        doc.name,
        {
            "notification_claimed_at": now_datetime(),
            "notification_claim_id": claim_id,
        },
        update_modified=False,
    )
    frappe.db.commit()
    return _ok(
        claimed=True,
        request_id=doc.name,
        approver_telegram_id=doc.approver_telegram_id,
        chat_id=doc.telegram_chat_id or doc.approver_telegram_id,
    )


@frappe.whitelist(methods=["POST"])
def release_access_request_notification(request_id: str, claim_id: str) -> dict:
    denied = _require_integration()
    if denied:
        return denied
    name = _lock_name(request_id)
    if not name:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    doc = frappe.get_doc("Access Request", name)
    if doc.notification_claim_id != claim_id:
        return _ok(released=False, reason="CLAIM_MISMATCH")
    frappe.db.set_value(
        "Access Request",
        doc.name,
        {"notification_claimed_at": None, "notification_claim_id": None},
        update_modified=False,
    )
    frappe.db.commit()
    return _ok(released=True)


@frappe.whitelist(methods=["POST"])
def mark_access_request_notified(
    request_id: str,
    claim_id: str,
    telegram_message_id: str,
    telegram_chat_id: str,
) -> dict:
    denied = _require_integration()
    if denied:
        return denied
    name = _lock_name(request_id)
    if not name:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    doc = frappe.get_doc("Access Request", name)
    if doc.notification_sent_at:
        if str(doc.telegram_message_id or "") == str(telegram_message_id or ""):
            return _ok(notified=True, idempotent=True, request_id=doc.name)
        return _fail("ALREADY_NOTIFIED", "This request already has a notification.", 409)
    if doc.notification_claim_id != claim_id:
        return _fail("CLAIM_MISMATCH", "The notification claim has expired or was replaced.", 409)

    doc.notification_sent_at = now_datetime()
    doc.telegram_message_id = str(telegram_message_id)
    doc.telegram_chat_id = str(telegram_chat_id)
    doc.notification_claimed_at = None
    doc.notification_claim_id = None
    doc.flags.access_notification = True
    doc.add_history(
        "Telegram notification sent",
        actor="system",
        source="Activepieces",
        details={"message_id": str(telegram_message_id), "chat_id": str(telegram_chat_id)},
    )
    doc.save(ignore_permissions=True)
    frappe.db.commit()
    return _ok(notified=True, request_id=doc.name)


# ---------------------------------------------------------------------------
# decision
# ---------------------------------------------------------------------------
@frappe.whitelist(methods=["POST"])
def decide_access_request(
    request_id: str,
    decision: str,
    approver: str,
    telegram_user_id: str,
    telegram_message_id: str = "",
    telegram_chat_id: str = "",
    callback_id: str = "",
    comment: str = "",
) -> dict:
    """The only supported decision path.

    Returns 200 with ``idempotent=true`` when the exact same callback is
    replayed, 409 when another decision already exists, 410 when the button
    TTL expired, 403 for a wrong approver/Telegram identity.
    """
    denied = _require_integration()
    if denied:
        return denied

    decision_value = strip(str(decision or "")).lower()
    if decision_value in {"approve", "approved", "accept"}:
        decision_value = "approve"
    elif decision_value in {"reject", "rejected", "decline"}:
        decision_value = "reject"
    else:
        return _fail("VALIDATION", "decision must be approve or reject.", 422)

    if not callback_id:
        return _fail("VALIDATION", "callback_id is required for replay protection.", 422)
    if len(strip(comment or "")) > MAX_COMMENT:
        return _fail("VALIDATION", f"Comment is too long (maximum {MAX_COMMENT} characters).", 422)
    if not telegram_user_id:
        return _fail("VALIDATION", "telegram_user_id is required.", 422)

    name = _lock_name(request_id)
    if not name:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    doc = frappe.get_doc("Access Request", name)

    if doc.status in {"Approved", "Rejected"}:
        if doc.decision_callback_id and doc.decision_callback_id == callback_id:
            return _ok(
                idempotent=True,
                already_processed=True,
                request_id=doc.name,
                status=doc.status,
                decided_at=str(doc.approved_at or doc.rejected_at or ""),
                decided_by=doc.decision_by,
            )
        return _fail(
            "ALREADY_DECIDED",
            "The request already has a final decision.",
            409,
            status=doc.status,
        )
    if doc.status != "Pending":
        return _fail("INVALID_STATE", "Only a Pending request can be decided.", 409)

    if strip(str(approver or "")) != doc.approver:
        return _fail("FORBIDDEN", "The supplied approver is not the assigned approver.", 403)
    if strip(str(telegram_user_id)) != strip(str(doc.approver_telegram_id or "")):
        return _fail("FORBIDDEN", "Telegram user is not the assigned approver.", 403)
    if doc.telegram_message_id and strip(str(telegram_message_id)) != strip(
        str(doc.telegram_message_id)
    ):
        return _fail("STALE_MESSAGE", "This button belongs to another notification.", 409)
    if doc.telegram_chat_id and telegram_chat_id and strip(str(telegram_chat_id)) != strip(
        str(doc.telegram_chat_id)
    ):
        return _fail("STALE_CHAT", "This button was sent to another chat.", 409)

    ttl_hours = cint(frappe.conf.get("access_request_ttl_hours")) or 72
    expires_at = add_to_date(get_datetime(doc.created_at), hours=ttl_hours)
    if now_datetime() > expires_at:
        return _fail(
            "EXPIRED",
            "The approval window has expired.",
            410,
            expires_at=str(expires_at),
        )

    now = now_datetime()
    doc.status = "Approved" if decision_value == "approve" else "Rejected"
    doc.decision_by = doc.approver
    doc.decision_source = "Telegram"
    doc.decision_comment = strip(comment or "") or None
    doc.telegram_user_id = str(telegram_user_id)
    doc.telegram_message_id = str(telegram_message_id or doc.telegram_message_id or "")
    doc.telegram_chat_id = str(telegram_chat_id or doc.telegram_chat_id or "")
    doc.decision_callback_id = callback_id
    if decision_value == "approve":
        doc.approved_at = now
        doc.rejected_at = None
    else:
        doc.rejected_at = now
        doc.approved_at = None
    doc.flags.access_decision = True
    doc.add_history(
        action="Approved" if decision_value == "approve" else "Rejected",
        actor=doc.approver,
        source="Telegram",
        comment=doc.decision_comment,
        details={
            "telegram_user_id": str(telegram_user_id),
            "telegram_message_id": str(telegram_message_id),
            "callback_id": callback_id,
        },
    )
    doc.save(ignore_permissions=True)
    frappe.db.commit()

    return _ok(
        idempotent=False,
        request_id=doc.name,
        status=doc.status,
        decided_at=str(now),
        decided_by=doc.approver,
    )


@frappe.whitelist(methods=["POST"])
def list_users_for_integration(search: str = "") -> dict:
    """Return enabled users for approver/employee selectors.

    The standard ``/api/resource/User`` listing is filtered by the service
    account's own permissions; this method intentionally uses ``frappe.get_all``
    and exposes only the public profile fields.
    """
    denied = _require_integration()
    if denied:
        return denied
    filters = {"enabled": 1}
    or_filters = None
    if strip(str(search or "")):
        term = f"%{strip(str(search))}%"
        or_filters = [["full_name", "like", term], ["email", "like", term], ["name", "like", term]]
    rows = frappe.get_all(
        "User",
        filters=filters,
        or_filters=or_filters,
        fields=["name", "email", "full_name", "enabled", "user_type"],
        order_by="full_name asc",
        limit_page_length=0,
    )
    users = []
    for row in rows:
        if row.get("user_type") == "Website User":
            continue
        # The built-in Administrator/Guest profiles are not selectable business
        # users and can collide with demo profile emails.
        if row["name"] in {"Administrator", "Guest"}:
            continue
        profile = frappe.get_doc("User", row["name"])
        users.append(
            {
                "name": profile.name,
                "email": profile.email or profile.name,
                "full_name": profile.full_name or profile.name,
                "enabled": bool(profile.enabled),
                "roles": frappe.get_roles(profile.name),
                "telegram_user_id": profile.get("telegram_user_id") or "",
                "telegram_chat_id": profile.get("telegram_chat_id") or "",
            }
        )
    return _ok(users=users)


def _user_profile(doc) -> dict:
    return {
        "name": doc.name,
        "email": doc.email or doc.name,
        "full_name": doc.full_name or doc.name,
        "enabled": bool(doc.enabled),
        "roles": frappe.get_roles(doc.name),
        "telegram_user_id": doc.get("telegram_user_id") or "",
        "telegram_chat_id": doc.get("telegram_chat_id") or "",
    }


def _normalise_roles(roles: Any) -> list[str]:
    if roles is None:
        return []
    if isinstance(roles, str):
        text = roles.strip()
        if not text:
            return []
        try:
            parsed = json.loads(text)
            roles = parsed if isinstance(parsed, list) else [text]
        except Exception:
            roles = [item.strip() for item in text.split(",") if item.strip()]
    if not isinstance(roles, (list, tuple, set)):
        return []
    return sorted({strip(str(item)) for item in roles if strip(str(item))})


@frappe.whitelist(methods=["POST"])
def upsert_user(
    email: str,
    full_name: str,
    password: str = "",
    roles: Any = None,
    telegram_user_id: str = "",
    telegram_chat_id: str = "",
    enabled: Any = True,
) -> dict:
    """Create or update an ERPNext user from the AccessFlow admin UI/API.

    ERPNext remains the source of truth: the Integration Service calls this
    method, then refreshes its own projection and the request-service copy.
    Only AccessFlow roles can be granted through this endpoint.
    """
    denied = _require_integration()
    if denied:
        return denied

    email = strip(str(email or "")).lower()
    full_name = strip(str(full_name or ""))
    password = str(password or "")
    telegram_user_id = strip(str(telegram_user_id or ""))
    telegram_chat_id = strip(str(telegram_chat_id or "")) or telegram_user_id
    desired_roles = _normalise_roles(roles)
    enabled_flag = enabled if isinstance(enabled, bool) else str(enabled).lower() not in {"0", "false", "no", "off"}

    if not email:
        return _fail("VALIDATION", "Email is required.", 422)
    try:
        validate_email_address(email)
    except frappe.ValidationError:
        return _fail("VALIDATION", "A valid email is required.", 422)
    if len(full_name) < 2:
        return _fail("VALIDATION", "Full name must contain at least 2 characters.", 422)
    if password and len(password) < MIN_PASSWORD_LENGTH:
        return _fail("VALIDATION", f"Password must contain at least {MIN_PASSWORD_LENGTH} characters.", 422)
    if not desired_roles:
        return _fail("VALIDATION", "At least one AccessFlow role is required.", 422)
    unknown = set(desired_roles) - ACCESSFLOW_ROLES
    if unknown:
        return _fail("VALIDATION", "Unsupported role(s): " + ", ".join(sorted(unknown)), 422)
    if email in {"administrator", "guest"}:
        return _fail("VALIDATION", "The built-in Administrator/Guest user cannot be managed here.", 422)

    original_user = frappe.session.user
    try:
        # User creation and role assignment are administrative operations; the
        # endpoint itself is protected by the integration token.
        frappe.set_user("Administrator")
        if frappe.db.exists("User", email):
            doc = frappe.get_doc("User", email)
        else:
            doc = frappe.new_doc("User")
            doc.email = email
            doc.user_type = "System User"
            doc.send_welcome_email = 0

        doc.first_name = full_name
        doc.full_name = full_name
        doc.enabled = 1 if enabled_flag else 0
        doc.telegram_user_id = telegram_user_id
        doc.telegram_chat_id = telegram_chat_id
        if password:
            doc.new_password = password
        doc.save(ignore_permissions=True) if doc.name else doc.insert(ignore_permissions=True)

        current_roles = set(frappe.get_roles(doc.name)) & ACCESSFLOW_ROLES
        to_remove = current_roles - set(desired_roles)
        to_add = set(desired_roles) - current_roles
        if to_remove:
            doc.remove_roles(*sorted(to_remove))
        if to_add:
            doc.add_roles(*sorted(to_add))
        doc.save(ignore_permissions=True)
        frappe.db.commit()
    except frappe.ValidationError as exc:
        frappe.db.rollback()
        return _fail("VALIDATION", str(exc), 422)
    except frappe.PermissionError as exc:
        frappe.db.rollback()
        return _fail("FORBIDDEN", str(exc), 403)
    except Exception as exc:
        frappe.db.rollback()
        return _fail("USER_UPSERT_FAILED", str(exc), 500)
    finally:
        frappe.set_user(original_user)

    doc = frappe.get_doc("User", email)
    return _ok(user=_user_profile(doc))


@frappe.whitelist(methods=["POST"])
def get_user_profile(user: str) -> dict:
    """Return a user's public profile and roles to the integration service.

    Frappe's standard ``/api/resource/User`` endpoint does not expose the
    ``Has Role`` child table to a service account by default, so the Go
    services use this narrow, integration-token-protected method instead.
    """
    denied = _require_integration()
    if denied:
        return denied
    if not user or not frappe.db.exists("User", user):
        return _fail("NOT_FOUND", "User not found.", 404)
    doc = frappe.get_doc("User", user)
    return _ok(
        user={
            "name": doc.name,
            "email": doc.email or doc.name,
            "full_name": doc.full_name or doc.name,
            "enabled": bool(doc.enabled),
            "roles": frappe.get_roles(doc.name),
            "telegram_user_id": doc.get("telegram_user_id") or "",
            "telegram_chat_id": doc.get("telegram_chat_id") or "",
        }
    )


@frappe.whitelist(methods=["POST"])
def get_access_request_for_flow(request_id: str) -> dict:
    """Read-only projection used by Activepieces before accepting a callback.

    Activepieces still re-checks the Telegram user against
    ``approver_telegram_id``, but ERPNext never relies on that client-side
    check: ``decide_access_request`` performs all checks again.
    """
    denied = _require_integration()
    if denied:
        return denied
    doc = _get_request(request_id)
    if not doc:
        return _fail("NOT_FOUND", "Access Request not found.", 404)
    return _ok(request=_serialize(doc))


def webhook_signature_ok(raw_body: bytes) -> bool:
    """Optional Frappe HMAC verification helper for non-Frappe consumers.

    Kept here for tests and for documentation: Frappe sets
    ``X-Frappe-Webhook-Signature`` when Webhook.enable_security is on.
    """
    secret = (frappe.conf.get("access_webhook_secret") or "").encode()
    received = _request_header("X-Frappe-Webhook-Signature")
    if not secret or not received:
        return False
    expected = hmac.new(secret, raw_body, hashlib.sha256).digest()
    import base64

    return hmac.compare_digest(base64.b64encode(expected).decode(), received)
