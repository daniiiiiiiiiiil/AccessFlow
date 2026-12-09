"""Idempotent ERPNext bootstrap for AccessFlow.

Run with::

    bench --site frontend execute access_management.setup.bootstrap.run

The script creates roles, demo users, services, custom fields, API credentials
and the two outbound webhooks. It is safe to run repeatedly; it updates
existing records instead of duplicating them.
"""

from __future__ import annotations

import json
import os
from typing import Any

import frappe
from frappe.custom.doctype.custom_field.custom_field import create_custom_field
from frappe.utils import add_days, now_datetime
from frappe.utils.password import set_encrypted_password, update_password

SERVICES = [
    ("JIRA", "Jira", "Development", "Issue and project tracking"),
    ("GITLAB", "GitLab", "Development", "Source control and CI/CD"),
    ("EMAIL", "Corporate Email", "Communication", "Mailbox and distribution lists"),
    ("ONE_C", "1C", "Finance", "Accounting and ERP contour"),
    ("TEST_ENV", "Test Environment", "Infrastructure", "Shared QA / staging stand"),
    ("VPN", "Corporate VPN", "Infrastructure", "Remote network access"),
]

WEBHOOK_DATA_FIELDS = [
    ("request_id", "request_id"),
    ("employee", "employee"),
    ("employee_name", "employee_name"),
    ("requester", "requester"),
    ("requester_name", "requester_name"),
    ("approver", "approver"),
    ("approver_name", "approver_name"),
    ("services", "services"),
    ("reason", "reason"),
    ("start_date", "start_date"),
    ("end_date", "end_date"),
    ("status", "status"),
    ("created_at", "created_at"),
    ("approved_at", "approved_at"),
    ("rejected_at", "rejected_at"),
    ("decision_comment", "decision_comment"),
    ("decision_by", "decision_by"),
    ("decision_source", "decision_source"),
    ("telegram_message_id", "telegram_message_id"),
    ("telegram_chat_id", "telegram_chat_id"),
    ("approver_telegram_id", "approver_telegram_id"),
    ("notification_sent_at", "notification_sent_at"),
]


def _env(name: str, default: str = "") -> str:
    return (os.environ.get(name) or frappe.conf.get(name) or default).strip()


def _log(message: str) -> None:
    print(f"[accessflow-bootstrap] {message}")


def _ensure_erpnext_setup() -> None:
    """Complete the first-run ERPNext wizard without relying on its browser UI.

    Newer Frappe/ERPNext setup wizards can be rendered without a country field;
    calling setup_complete with a missing country then crashes in
    install_fixtures (``NoneType.replace``). AccessFlow owns the initial setup,
    so it supplies country/currency/company explicitly.
    """
    if frappe.db.count("Company") > 0:
        if not frappe.db.get_single_value("System Settings", "setup_complete"):
            frappe.db.set_single_value("System Settings", "setup_complete", 1)
            frappe.db.commit()
            _log("ERPNext company exists; setup_complete set to 1")
        return

    from erpnext.setup.setup_wizard.operations import install_fixtures as fixtures

    country = _env("ERP_SETUP_COUNTRY", "Russian Federation")
    if not frappe.db.exists("Country", country):
        country = "Russian Federation"
    currency = _env("ERP_SETUP_CURRENCY", "RUB")
    timezone = _env("ERP_SETUP_TIMEZONE", "Europe/Moscow")
    language = _env("ERP_SETUP_LANGUAGE", "ru")
    company_name = _env("ERP_SETUP_COMPANY_NAME", "AccessFlow Technologies")
    company_abbr = _env("ERP_SETUP_COMPANY_ABBR", "AFT")
    domain = _env("ERP_SETUP_DOMAIN", "Services")
    chart = _env("ERP_SETUP_CHART_OF_ACCOUNTS", "Standard")
    today = now_datetime().date()
    fy_start = _env("ERP_SETUP_FY_START", f"{today.year}-01-01")
    fy_end = _env("ERP_SETUP_FY_END", f"{today.year + 1}-12-31")

    _log(
        f"ERPNext setup: country={country}, currency={currency}, "
        f"company={company_name} ({company_abbr})"
    )
    try:
        fixtures.install(country)
        frappe.db.commit()
        args = frappe._dict(
            company_name=company_name,
            company_abbr=company_abbr,
            fy_start_date=fy_start,
            fy_end_date=fy_end,
            country=country,
            currency=currency,
            timezone=timezone,
            language=language,
            chart_of_accounts=chart,
            domain=domain,
            setup_demo=0,
        )
        fixtures.install_company(args)
        frappe.db.commit()
        fixtures.install_defaults(args)
        frappe.db.commit()
        settings = frappe.get_single("System Settings")
        settings.update(
            {
                "country": country,
                "currency": currency,
                "time_zone": timezone,
                "language": language,
                "setup_complete": 1,
            }
        )
        settings.save(ignore_permissions=True)
        frappe.db.set_default("desktop:home_page", "workspace")
        frappe.db.commit()
        frappe.clear_cache()
        _log("ERPNext setup completed")
    except Exception:
        frappe.db.rollback()
        raise


def _ensure_roles() -> None:
    roles = [
        ("Access Requester", 1),
        ("Access Approver", 1),
        ("Access Admin", 1),
        ("Access Integration", 0),
    ]
    for role_name, desk_access in roles:
        if frappe.db.exists("Role", role_name):
            frappe.db.set_value("Role", role_name, "desk_access", desk_access, update_modified=False)
        else:
            frappe.get_doc(
                {
                    "doctype": "Role",
                    "role_name": role_name,
                    "desk_access": desk_access,
                }
            ).insert(ignore_permissions=True)


def _ensure_custom_fields() -> None:
    fields = [
        {
            "fieldname": "telegram_user_id",
            "label": "Telegram User ID",
            "fieldtype": "Data",
            "insert_after": "mobile_no",
            "description": "Numeric Telegram id used to verify approval callbacks",
            "no_copy": 1,
        },
        {
            "fieldname": "telegram_chat_id",
            "label": "Telegram Chat ID",
            "fieldtype": "Data",
            "insert_after": "telegram_user_id",
            "description": "Private chat id; defaults to the Telegram user id",
            "no_copy": 1,
        },
    ]
    for field in fields:
        if not frappe.db.exists("Custom Field", {"dt": "User", "fieldname": field["fieldname"]}):
            create_custom_field("User", field)


def _ensure_user(
    email: str,
    first_name: str,
    roles: list[str],
    password: str | None,
    telegram_user_id: str = "",
    telegram_chat_id: str = "",
) -> None:
    if not email:
        return
    if frappe.db.exists("User", email):
        user = frappe.get_doc("User", email)
    else:
        user = frappe.get_doc(
            {
                "doctype": "User",
                "email": email,
                "first_name": first_name or email.split("@")[0],
                "send_welcome_email": 0,
                "user_type": "System User",
                "enabled": 1,
            }
        )
        user.insert(ignore_permissions=True)

    user.enabled = 1
    user.user_type = "System User"
    if not user.full_name:
        user.full_name = first_name or email
    user.save(ignore_permissions=True)

    if password:
        update_password(email, password)
    for role in roles:
        user.add_roles(role)

    updates: dict[str, Any] = {}
    if telegram_user_id:
        updates["telegram_user_id"] = str(telegram_user_id)
    if telegram_chat_id or telegram_user_id:
        updates["telegram_chat_id"] = str(telegram_chat_id or telegram_user_id)
    if updates:
        for key, value in updates.items():
            frappe.db.set_value("User", email, key, value, update_modified=False)


def _ensure_api_credentials(email: str, api_key: str, api_secret: str) -> None:
    if not email or not api_key or not api_secret:
        _log("API credentials not configured; skipping")
        return
    # api_key is a normal Data field; api_secret lives in the encrypted
    # __Auth table and is read by Frappe's token authentication.
    frappe.db.set_value("User", email, "api_key", api_key, update_modified=False)
    set_encrypted_password("User", email, api_secret, "api_secret")
    frappe.db.commit()
    _log(f"API credentials written for {email}")


def _ensure_services() -> None:
    for code, name, category, description in SERVICES:
        if frappe.db.exists("Access Service", code):
            doc = frappe.get_doc("Access Service", code)
            doc.service_name = name
            doc.category = category
            doc.description = description
            doc.is_active = 1
            doc.save(ignore_permissions=True)
        else:
            frappe.get_doc(
                {
                    "doctype": "Access Service",
                    "code": code,
                    "service_name": name,
                    "category": category,
                    "description": description,
                    "is_active": 1,
                }
            ).insert(ignore_permissions=True)


def _upsert_webhook(
    name: str,
    event: str,
    url: str,
    condition: str,
    webhook_secret: str = "",
    enable_security: bool = False,
) -> None:
    if not url:
        _log(f"Webhook {name} skipped: URL is empty")
        return
    exists = bool(frappe.db.exists("Webhook", name))
    if exists:
        doc = frappe.get_doc("Webhook", name)
    else:
        doc = frappe.new_doc("Webhook")
        doc.name = name

    doc.webhook_doctype = "Access Request"
    doc.webhook_docevent = event
    doc.request_url = url
    doc.request_method = "POST"
    doc.request_structure = ""
    doc.condition = condition
    doc.enabled = 1
    doc.timeout = 10
    doc.is_dynamic_url = 0
    doc.enable_security = 1 if enable_security else 0
    if enable_security:
        doc.webhook_secret = webhook_secret

    doc.webhook_headers = []
    doc.append("webhook_headers", {"key": "Content-Type", "value": "application/json"})
    doc.append(
        "webhook_headers",
        {"key": "X-Access-Webhook-Token", "value": _env("ERPNEXT_WEBHOOK_SECRET")},
    )
    doc.append("webhook_headers", {"key": "X-AccessFlow-Source", "value": "erpnext"})

    doc.webhook_data = []
    for key, fieldname in WEBHOOK_DATA_FIELDS:
        doc.append("webhook_data", {"key": key, "fieldname": fieldname})

    if exists:
        doc.save(ignore_permissions=True)
    else:
        doc.insert(ignore_permissions=True)
    _log(f"Webhook {name} -> {url} ({event})")


ACCESSFLOW_PROJECT = {
    "name": "AccessFlow",
    "description": (
        "Единый контур согласования доступов: ERPNext как источник истины, "
        "Go-сервисы Request/Integration, Activepieces и Telegram-кнопки."
    ),
    "start": "2026-11-01",
    "end": "2026-12-31",
    # ERPNext Project list defaults to status=Open; a completed project would
    # be invisible until the user changes the filter.
    "status": "Open",
    "percent_complete": 58,
}

ACCESSFLOW_TASKS = [
    {
        "subject": "Разработка Request Service",
        "description": "Реализовать создание заявок, state machine, идемпотентность и проекцию пользователей.",
        "start": "2026-11-01",
        "end": "2026-11-07",
        "priority": "High",
        "responsible": "admin",
    },
    {
        "subject": "Разработка Integration Service",
        "description": "Реализовать gRPC/ERPNext-клиент, синхронизацию заявок и outbox-публикацию.",
        "start": "2026-11-03",
        "end": "2026-11-12",
        "priority": "High",
        "responsible": "admin",
    },
    {
        "subject": "Настройка ERPNext",
        "description": "Настроить DocType Access Request, роли, права, webhooks и первичный setup.",
        "start": "2026-11-01",
        "end": "2026-11-05",
        "priority": "High",
        "responsible": "admin",
    },
    {
        "subject": "Интеграция Telegram",
        "description": "Настроить бота, inline-кнопки, callback Flow 2 и прокси через Activepieces.",
        "start": "2026-11-10",
        "end": "2026-11-18",
        "priority": "High",
        "responsible": "approver",
    },
    {
        "subject": "Настройка Activepieces",
        "description": "Развернуть Activepieces, импортировать Flow 1/2 и настроить webhooks.",
        "start": "2026-11-12",
        "end": "2026-11-22",
        "priority": "High",
        "responsible": "admin",
    },
    {
        "subject": "Тестирование согласований",
        "description": "Проверить создание заявки, Telegram-согласование, отклонение и защиту от повторных решений.",
        "start": "2026-11-20",
        "end": "2026-12-02",
        "priority": "High",
        "responsible": "approver",
    },
    {
        "subject": "Развёртывание проекта",
        "description": "Поднять Docker Compose, выполнить bootstrap, проверить health/API/UI и подготовить архив.",
        "start": "2026-12-03",
        "end": "2026-12-08",
        "priority": "Medium",
        "responsible": "admin",
    },
    {
        "subject": "Настроить мониторинг Activepieces",
        "description": "Подключить health-check и алерты по падениям Flow и очередям Activepieces.",
        "start": "2026-12-09",
        "end": "2026-12-12",
        "priority": "High",
        "responsible": "admin",
        "status": "Open",
    },
    {
        "subject": "Проверить резервное копирование ERPNext",
        "description": "Проверить backup/restore базы, файлов и конфигурации сайта.",
        "start": "2026-12-10",
        "end": "2026-12-15",
        "priority": "High",
        "responsible": "admin",
        "status": "Open",
    },
    {
        "subject": "Подготовить инструкцию для руководителей",
        "description": "Описать согласование в Telegram и действия при ошибке/повторном нажатии.",
        "start": "2026-12-10",
        "end": "2026-12-18",
        "priority": "Medium",
        "responsible": "approver",
        "status": "Open",
    },
    {
        "subject": "Провести пилот с отделом разработки",
        "description": "Создать реальные заявки, собрать обратную связь и проверить SLA.",
        "start": "2026-12-12",
        "end": "2026-12-20",
        "priority": "High",
        "responsible": "requester",
        "status": "Open",
    },
    {
        "subject": "Закрыть замечания по безопасности",
        "description": "Ротация Telegram-токена, проверка секретов и ограничение административного доступа.",
        "start": "2026-12-15",
        "end": "2026-12-25",
        "priority": "High",
        "responsible": "admin",
        "status": "Open",
    },
]


def _ensure_demo_project(
    admin_email: str,
    approver_email: str,
    requester_email: str,
) -> None:
    """Create the ERPNext demo Project and its seven linked Tasks.

    Existing Project/Task records are never overwritten wholesale. Missing
    fields are filled only on first creation; assignments are real ToDo rows
    linked to existing ERPNext users.
    """
    if frappe.db.count("Company") == 0:
        _log("Project seed skipped: no Company")
        return

    company = frappe.db.get_value("Company", {}, "name")
    project_name = frappe.db.get_value(
        "Project", {"project_name": ACCESSFLOW_PROJECT["name"]}, "name"
    )
    if not project_name:
        project = frappe.get_doc(
            {
                "doctype": "Project",
                "project_name": ACCESSFLOW_PROJECT["name"],
                "status": ACCESSFLOW_PROJECT["status"],
                "company": company,
                "expected_start_date": ACCESSFLOW_PROJECT["start"],
                "expected_end_date": ACCESSFLOW_PROJECT["end"],
                "percent_complete": ACCESSFLOW_PROJECT["percent_complete"],
                "notes": ACCESSFLOW_PROJECT["description"],
                "project_type": "Internal",
            }
        )
        project.insert(ignore_permissions=True)
        project_name = project.name
        _log(f"Project {project_name} created")
    else:
        project = frappe.get_doc("Project", project_name)
        # Only fill fields that are empty; do not overwrite user edits.
        changed = False
        for field, value in (
            ("company", company),
            ("expected_start_date", ACCESSFLOW_PROJECT["start"]),
            ("expected_end_date", ACCESSFLOW_PROJECT["end"]),
            ("notes", ACCESSFLOW_PROJECT["description"]),
        ):
            if not project.get(field):
                project.set(field, value)
                changed = True
        if project.status == "Completed":
            # Keep the demo project visible in the default ERPNext Project
            # list, which filters on status=Open.
            project.status = ACCESSFLOW_PROJECT["status"]
            changed = True
        if changed:
            project.save(ignore_permissions=True)
        _log(f"Project {project_name} already exists")

    user_map = {
        "admin": admin_email,
        "approver": approver_email if frappe.db.exists("User", approver_email) else admin_email,
        "requester": requester_email if frappe.db.exists("User", requester_email) else admin_email,
    }
    completed_on = ACCESSFLOW_PROJECT["end"]

    for spec in ACCESSFLOW_TASKS:
        responsible = user_map.get(spec["responsible"], admin_email)
        if not frappe.db.exists("User", responsible):
            responsible = admin_email
        task_status = spec.get("status", "Completed")
        is_completed = task_status == "Completed"

        task_name = frappe.db.get_value(
            "Task",
            {"project": project_name, "subject": spec["subject"]},
            "name",
        )
        if not task_name:
            task = frappe.get_doc(
                {
                    "doctype": "Task",
                    "subject": spec["subject"],
                    "project": project_name,
                    "company": company,
                    "status": task_status,
                    "priority": spec["priority"],
                    "description": spec["description"],
                    "exp_start_date": spec["start"],
                    "exp_end_date": spec["end"],
                    **({"completed_on": completed_on, "completed_by": responsible} if is_completed else {}),
                    "progress": 100 if is_completed else 0,
                }
            )
            task.insert(ignore_permissions=True)
            task_name = task.name
            _log(f"Task {task_name} created: {spec['subject']}")
        else:
            task = frappe.get_doc("Task", task_name)
            if not task.project:
                task.project = project_name
                task.save(ignore_permissions=True)
            _log(f"Task {task_name} already exists: {spec['subject']}")

        todo_exists = frappe.db.exists(
            "ToDo",
            {
                "reference_type": "Task",
                "reference_name": task_name,
                "allocated_to": responsible,
            },
        )
        if not todo_exists:
            frappe.get_doc(
                {
                    "doctype": "ToDo",
                    "description": f"Ответственный за задачу: {spec['subject']}",
                    "allocated_to": responsible,
                    "reference_type": "Task",
                    "reference_name": task_name,
                    "status": "Closed" if is_completed else "Open",
                    "date": completed_on if is_completed else spec["end"],
                }
            ).insert(ignore_permissions=True)


def _demo_insert(doctype: str, filters: dict, values: dict) -> str | None:
    """Insert one demo document if a natural-key match does not exist."""
    existing = frappe.db.get_value(doctype, filters, "name")
    if existing:
        return existing
    doc = frappe.get_doc(values)
    doc.insert(ignore_permissions=True)
    _log(f"{doctype} {doc.name} created")
    return doc.name


def _ensure_demo_business_data(company: str, admin_email: str) -> None:
    """Populate the main ERPNext modules with linked, realistic demo data.

    The seed is deliberately create-only: existing business documents are
    never updated or deleted. It reuses the existing company, groups, users,
    currencies and warehouses.
    """
    item_group = frappe.db.get_value("Item Group", {"is_group": 0}, "name") or "Services"
    stock_uom = frappe.db.get_value("UOM", {}, "name") or "Nos"
    supplier_group = frappe.db.get_value("Supplier Group", {"is_group": 0}, "name") or "All Supplier Groups"
    customer_group = frappe.db.get_value("Customer Group", {"is_group": 0}, "name") or "All Customer Groups"
    territory = frappe.db.get_value("Territory", {"is_group": 0}, "name") or "All Territories"

    items = [
        {
            "item_code": "AF-SRV-001",
            "item_name": "AccessFlow Platform Support",
            "item_group": item_group,
            "stock_uom": stock_uom,
            "is_stock_item": 0,
            "standard_rate": 120000,
            "description": "Ежемесячная поддержка контура согласования доступов AccessFlow.",
        },
        {
            "item_code": "AF-DEV-001",
            "item_name": "AccessFlow Demo Gateway",
            "item_group": item_group,
            "stock_uom": stock_uom,
            "is_stock_item": 1,
            "standard_rate": 65000,
            "valuation_rate": 45000,
            "description": "Демонстрационный шлюз AccessFlow для складского и производственного контура.",
        },
        {
            "item_code": "AF-LIC-001",
            "item_name": "AccessFlow Enterprise License",
            "item_group": item_group,
            "stock_uom": stock_uom,
            "is_stock_item": 0,
            "standard_rate": 240000,
            "description": "Годовая лицензия AccessFlow Enterprise.",
        },
        {
            "item_code": "AF-RAW-001",
            "item_name": "Controller Module",
            "item_group": item_group,
            "stock_uom": stock_uom,
            "is_stock_item": 1,
            "standard_rate": 18000,
            "valuation_rate": 12000,
            "description": "Комплектующий модуль для демонстрационного шлюза.",
        },
    ]
    for item in items:
        _demo_insert("Item", {"item_code": item["item_code"]}, {"doctype": "Item", **item})

    warehouse = _demo_insert(
        "Warehouse",
        {"warehouse_name": "AccessFlow Store"},
        {
            "doctype": "Warehouse",
            "warehouse_name": "AccessFlow Store",
            "company": company,
            "parent_warehouse": frappe.db.get_value(
                "Warehouse", {"is_group": 1, "company": company}, "name"
            ),
        },
    )
    warehouse = warehouse or "Stores"

    supplier = _demo_insert(
        "Supplier",
        {"supplier_name": "AccessFlow Demo Supplier"},
        {
            "doctype": "Supplier",
            "supplier_name": "AccessFlow Demo Supplier",
            "supplier_type": "Company",
            "supplier_group": supplier_group,
            "country": "Russian Federation",
            "default_currency": "RUB",
        },
    )
    customer = _demo_insert(
        "Customer",
        {"customer_name": "AccessFlow Demo Customer"},
        {
            "doctype": "Customer",
            "customer_name": "AccessFlow Demo Customer",
            "customer_type": "Company",
            "customer_group": customer_group,
            "territory": territory,
            "default_currency": "RUB",
        },
    )

    _demo_insert(
        "Purchase Order",
        {"supplier": supplier, "transaction_date": "2026-12-01"},
        {
            "doctype": "Purchase Order",
            "supplier": supplier,
            "company": company,
            "transaction_date": "2026-12-01",
            "schedule_date": "2026-12-10",
            "currency": "RUB",
            "conversion_rate": 1,
            "items": [
                {
                    "item_code": "AF-DEV-001",
                    "qty": 5,
                    "rate": 45000,
                    "schedule_date": "2026-12-10",
                    "warehouse": warehouse,
                }
            ],
        },
    )

    _demo_insert(
        "Sales Order",
        {"customer": customer, "transaction_date": "2026-12-02"},
        {
            "doctype": "Sales Order",
            "customer": customer,
            "company": company,
            "transaction_date": "2026-12-02",
            "delivery_date": "2026-12-12",
            "currency": "RUB",
            "conversion_rate": 1,
            "selling_price_list": "Standard Selling",
            "price_list_currency": "RUB",
            "plc_conversion_rate": 1,
            "order_type": "Sales",
            "items": [
                {
                    "item_code": "AF-SRV-001",
                    "qty": 1,
                    "rate": 120000,
                    "delivery_date": "2026-12-12",
                }
            ],
        },
    )

    _demo_insert(
        "Quotation",
        {"party_name": customer, "transaction_date": "2026-12-02"},
        {
            "doctype": "Quotation",
            "quotation_to": "Customer",
            "party_name": customer,
            "company": company,
            "transaction_date": "2026-12-02",
            "valid_till": "2026-12-31",
            "order_type": "Sales",
            "currency": "RUB",
            "conversion_rate": 1,
            "selling_price_list": "Standard Selling",
            "price_list_currency": "RUB",
            "plc_conversion_rate": 1,
            "items": [{"item_code": "AF-LIC-001", "qty": 1, "rate": 240000}],
        },
    )

    _demo_insert(
        "Stock Entry",
        {"remarks": "AF-STOCK-001 demo material receipt"},
        {
            "doctype": "Stock Entry",
            "stock_entry_type": "Material Receipt",
            "company": company,
            "remarks": "AF-STOCK-001 demo material receipt",
            "items": [
                {
                    "item_code": "AF-DEV-001",
                    "qty": 10,
                    "t_warehouse": warehouse,
                    "basic_rate": 45000,
                }
            ],
        },
    )

    debit_to = frappe.db.get_value(
        "Account", {"company": company, "account_type": "Receivable", "is_group": 0}, "name"
    )
    credit_to = frappe.db.get_value(
        "Account", {"company": company, "account_type": "Payable", "is_group": 0}, "name"
    )
    if debit_to:
        _demo_insert(
            "Sales Invoice",
            {"remarks": "AF-SI-001 demo sales invoice"},
            {
                "doctype": "Sales Invoice",
                "customer": customer,
                "company": company,
                "posting_date": "2026-12-03",
                "set_posting_time": 1,
                "remarks": "AF-SI-001 demo sales invoice",
                "currency": "RUB",
                "conversion_rate": 1,
                "selling_price_list": "Standard Selling",
                "price_list_currency": "RUB",
                "plc_conversion_rate": 1,
                "debit_to": debit_to,
                "items": [{"item_code": "AF-SRV-001", "qty": 1, "rate": 120000}],
            },
        )
    if credit_to:
        _demo_insert(
            "Purchase Invoice",
            {"remarks": "AF-PI-001 demo purchase invoice"},
            {
                "doctype": "Purchase Invoice",
                "supplier": supplier,
                "company": company,
                "posting_date": "2026-12-03",
                "set_posting_time": 1,
                "remarks": "AF-PI-001 demo purchase invoice",
                "currency": "RUB",
                "conversion_rate": 1,
                "credit_to": credit_to,
                "items": [{"item_code": "AF-DEV-001", "qty": 5, "rate": 45000}],
            },
        )

    _demo_insert(
        "Quality Procedure",
        {"quality_procedure_name": "AccessFlow Demo Quality Procedure"},
        {
            "doctype": "Quality Procedure",
            "quality_procedure_name": "AccessFlow Demo Quality Procedure",
            "procedure": (
                "1. Проверить заявку в ERPNext.<br>"
                "2. Согласовать доступ в Telegram.<br>"
                "3. Подтвердить результат и закрыть заявку."
            ),
        },
    )

    _demo_insert(
        "Issue",
        {"subject": "AccessFlow: проверка Telegram-кнопок"},
        {
            "doctype": "Issue",
            "subject": "AccessFlow: проверка Telegram-кнопок",
            "description": "Демонстрационное обращение по работе inline-кнопок согласования.",
            "status": "Open",
            "priority": "Medium",
            "raised_by": admin_email,
        },
    )

    lead = _demo_insert(
        "Lead",
        {"lead_name": "AccessFlow Demo Lead"},
        {
            "doctype": "Lead",
            "lead_name": "AccessFlow Demo Lead",
            "company_name": "Demo Prospect LLC",
            "email_id": "demo.lead@example.com",
            "status": "Open",
            "lead_owner": admin_email,
        },
    )
    _demo_insert(
        "Opportunity",
        {"opportunity_from": "Lead", "party_name": lead},
        {
            "doctype": "Opportunity",
            "opportunity_from": "Lead",
            "party_name": lead,
            "company": company,
            "opportunity_type": "Sales",
            "status": "Open",
            "transaction_date": "2026-12-04",
            "currency": "RUB",
            "conversion_rate": 1,
        },
    )

    _demo_insert(
        "Web Page",
        {"route": "accessflow-demo"},
        {
            "doctype": "Web Page",
            "title": "AccessFlow Demo",
            "route": "accessflow-demo",
            "published": 1,
            "content": "<p>Демонстрационная страница AccessFlow: управление доступами и согласование в Telegram.</p>",
        },
    )

    # Tools/Settings: a real print format and a disabled notification template.
    _demo_insert(
        "Print Format",
        {"name": "AccessFlow Access Request Print"},
        {
            "doctype": "Print Format",
            "name": "AccessFlow Access Request Print",
            "doc_type": "Access Request",
            "module": "Access Management",
            "standard": "No",
            "custom_format": 1,
            "html": (
                "<div class='print-format'>"
                "<h2>AccessFlow — заявка на доступ</h2>"
                "<p>Номер: {{ doc.name }}</p>"
                "<p>Сотрудник: {{ doc.employee_name }}</p>"
                "<p>Статус: {{ doc.status }}</p>"
                "<p>Причина: {{ doc.reason }}</p>"
                "</div>"
            ),
        },
    )
    _demo_insert(
        "Notification",
        {"subject": "AccessFlow: новая заявка на доступ"},
        {
            "doctype": "Notification",
            "subject": "AccessFlow: новая заявка на доступ",
            "document_type": "Access Request",
            "event": "New",
            "channel": "System Notification",
            "condition": "doc.status == 'Pending'",
            "enabled": 0,
        },
    )

    # Assets: one category and one fixed asset, using the standard chart.
    asset_accounts = {
        "fixed_asset_account": frappe.db.get_value(
            "Account", {"company": company, "account_type": "Fixed Asset", "is_group": 0}, "name"
        ),
        "accumulated_depreciation_account": frappe.db.get_value(
            "Account", {"company": company, "account_type": "Accumulated Depreciation", "is_group": 0}, "name"
        ),
        "depreciation_expense_account": frappe.db.get_value(
            "Account", {"company": company, "account_type": "Depreciation", "is_group": 0}, "name"
        ),
        "capital_work_in_progress_account": frappe.db.get_value(
            "Account", {"company": company, "account_type": "Capital Work in Progress", "is_group": 0}, "name"
        ),
    }
    if all(asset_accounts.values()):
        category = _demo_insert(
            "Asset Category",
            {"asset_category_name": "AccessFlow Demo Equipment"},
            {
                "doctype": "Asset Category",
                "asset_category_name": "AccessFlow Demo Equipment",
                "accounts": [{"company_name": company, **asset_accounts}],
            },
        )
        fixed_item = _demo_insert(
            "Item",
            {"item_code": "AF-AST-001"},
            {
                "doctype": "Item",
                "item_code": "AF-AST-001",
                "item_name": "AccessFlow Demo Laptop",
                "item_group": item_group,
                "stock_uom": stock_uom,
                "is_stock_item": 0,
                "is_fixed_asset": 1,
                "asset_category": category,
            },
        )
        location = _demo_insert(
            "Location",
            {"location_name": "AccessFlow Office"},
            {"doctype": "Location", "location_name": "AccessFlow Office"},
        )
        _demo_insert(
            "Asset",
            {"asset_name": "AccessFlow Demo Laptop"},
            {
                "doctype": "Asset",
                "company": company,
                "item_code": fixed_item,
                "asset_name": "AccessFlow Demo Laptop",
                "asset_category": category,
                "location": location,
                "purchase_date": "2026-12-03",
                "available_for_use_date": "2026-12-03",
                "gross_purchase_amount": 180000,
            },
        )

    # Manufacturing: a simple BOM and draft Work Order for the demo gateway.
    bom = _demo_insert(
        "BOM",
        {"item": "AF-DEV-001", "company": company},
        {
            "doctype": "BOM",
            "item": "AF-DEV-001",
            "company": company,
            "quantity": 1,
            "uom": stock_uom,
            "currency": "RUB",
            "conversion_rate": 1,
            "with_operations": 0,
            "items": [
                {"item_code": "AF-RAW-001", "qty": 1, "uom": stock_uom, "rate": 12000}
            ],
        },
    )
    if bom:
        bom_doc = frappe.get_doc("BOM", bom)
        if bom_doc.docstatus == 0:
            bom_doc.submit()
            _log(f"BOM {bom} submitted")
        _demo_insert(
            "Work Order",
            {"production_item": "AF-DEV-001", "bom_no": bom, "company": company},
            {
                "doctype": "Work Order",
                "production_item": "AF-DEV-001",
                "bom_no": bom,
                "company": company,
                "qty": 2,
                "fg_warehouse": warehouse,
                "planned_start_date": "2026-12-05 10:00:00",
                "status": "Draft",
            },
        )


def _ensure_access_overview_report() -> None:
    """Aggregate report required for the ERPNext demo/acceptance."""
    name = "Access Request Overview"
    query = """
SELECT
  SUM(CASE WHEN status = 'Pending' THEN 1 ELSE 0 END) AS `Pending`,
  SUM(CASE WHEN status = 'Approved' THEN 1 ELSE 0 END) AS `Approved`,
  SUM(CASE WHEN status = 'Rejected' THEN 1 ELSE 0 END) AS `Rejected`,
  COUNT(*) AS `Total`,
  ROUND(
    AVG(
      CASE
        WHEN status = 'Approved'
          AND approved_at IS NOT NULL
          AND approved_at >= creation
        THEN TIMESTAMPDIFF(MINUTE, creation, approved_at)
      END
    ) / 60,
    2
  ) AS `Avg Approval (hours)`
FROM `tabAccess Request`
""".strip()
    if frappe.db.exists("Report", name):
        report = frappe.get_doc("Report", name)
        if report.query != query:
            report.query = query
            report.save(ignore_permissions=True)
            _log(f"Report {name} query updated")
        return
    frappe.get_doc(
        {
            "doctype": "Report",
            "report_name": name,
            "ref_doctype": "Access Request",
            "report_type": "Query Report",
            "is_standard": "No",
            "module": "Access Management",
            "query": query,
            "roles": [{"role": "Access Admin"}, {"role": "System Manager"}],
        }
    ).insert(ignore_permissions=True)
    _log(f"Report {name} created")


def _ensure_report() -> None:
    """Create a simple Desk-visible query report.

    The primary product dashboard is the React UI; this report keeps the
    ERPNext Desk useful for administrators without duplicating analytics code.
    """
    name = "Access Requests Summary"
    if frappe.db.exists("Report", name):
        return
    query = """
SELECT
  name AS `Request ID`,
  employee_name AS `Employee`,
  requester_name AS `Requester`,
  approver_name AS `Approver`,
  status AS `Status`,
  start_date AS `Start`,
  end_date AS `End`,
  creation AS `Created`
FROM `tabAccess Request`
ORDER BY creation DESC
""".strip()
    frappe.get_doc(
        {
            "doctype": "Report",
            "report_name": name,
            "ref_doctype": "Access Request",
            "report_type": "Query Report",
            "is_standard": "No",
            "query": query,
            "module": "Access Management",
        }
    ).insert(ignore_permissions=True)
    _log(f"Report {name} created")


def _ensure_webhooks() -> None:
    token = _env("ERPNEXT_WEBHOOK_SECRET")
    if not token:
        raise RuntimeError("ERPNEXT_WEBHOOK_SECRET is required")

    go_url = _env("ERPNEXT_GO_WEBHOOK_URL", "http://integration-service:8080/webhooks/erpnext")
    go_condition = 'doc.status in ["Pending", "Approved", "Rejected"]'
    _upsert_webhook(
        "Access Request to Go Integration (insert)",
        "after_insert",
        go_url,
        go_condition,
        webhook_secret=token,
        enable_security=True,
    )
    _upsert_webhook(
        "Access Request to Go Integration (update)",
        "on_update",
        go_url,
        go_condition,
        webhook_secret=token,
        enable_security=True,
    )

    ap_url = _env("ACTIVEPIECES_WEBHOOK_URL")
    ap_condition = 'doc.status == "Pending" and not doc.notification_sent_at'
    _upsert_webhook(
        "Access Request to Activepieces (insert)",
        "after_insert",
        ap_url,
        ap_condition,
        enable_security=False,
    )
    _upsert_webhook(
        "Access Request to Activepieces (update)",
        "on_update",
        ap_url,
        ap_condition,
        enable_security=False,
    )


def _seed_demo_requests(
    requester: str,
    approver: str,
    services: list[str],
) -> None:
    if _env("SEED_DEMO_DATA", "true").lower() not in {"1", "true", "yes"}:
        _log("Demo data disabled")
        return
    if frappe.db.count("Access Request") > 0:
        _log("Access Request already has data; demo seed skipped")
        return
    if not requester or not approver:
        _log("Demo users not configured; demo seed skipped")
        return

    today = now_datetime().date()
    specs = [
        (
            "Pending",
            ["JIRA", "GITLAB"],
            "Onboarding to the platform team; needs issue tracking and repository access.",
            add_days(today, 1),
            add_days(today, 90),
        ),
        (
            "Approved",
            ["EMAIL"],
            "Corporate mailbox for a new project coordinator.",
            add_days(today, -12),
            add_days(today, 180),
        ),
        (
            "Rejected",
            ["TEST_ENV", "VPN"],
            "Access to the shared staging stand for a short integration test.",
            add_days(today, -6),
            add_days(today, 14),
        ),
    ]

    for status, codes, reason, start, end in specs:
        doc = frappe.get_doc(
            {
                "doctype": "Access Request",
                "employee": requester,
                "requester": requester,
                "approver": approver,
                "services": [{"service": code} for code in codes],
                "reason": reason,
                "start_date": start,
                "end_date": end,
                "status": "Pending",
                "created_at": add_days(now_datetime(), -3 if status == "Pending" else -14),
            }
        )
        doc.flags.access_submit = True
        doc.flags.access_bootstrap = True
        doc.insert(ignore_permissions=True)
        if status == "Pending":
            doc.flags.access_notification = True
            doc.notification_sent_at = None
            doc.save(ignore_permissions=True)
        else:
            doc.status = status
            if status == "Approved":
                doc.approved_at = add_days(now_datetime(), -13)
            else:
                doc.rejected_at = add_days(now_datetime(), -13)
            doc.decision_by = approver
            doc.decision_source = "Telegram"
            doc.decision_comment = "Demo bootstrap decision."
            doc.telegram_user_id = _env("DEMO_APPROVER_TELEGRAM_ID")
            doc.flags.access_decision = True
            doc.add_history(
                action=status,
                actor=approver,
                source="Telegram",
                comment="Demo bootstrap decision.",
            )
            doc.save(ignore_permissions=True)
    frappe.db.commit()
    _log("Demo requests created")


def _write_site_config() -> None:
    from frappe.installer import update_site_config

    values = {
        "access_integration_token": _env("ERPNEXT_INTEGRATION_TOKEN"),
        "access_webhook_secret": _env("ERPNEXT_WEBHOOK_SECRET"),
        "access_activepieces_webhook_url": _env("ACTIVEPIECES_WEBHOOK_URL"),
        "access_request_ttl_hours": int(_env("ACCESS_REQUEST_TTL_HOURS", "72") or 72),
    }
    for key, value in values.items():
        if frappe.conf.get(key) != value:
            update_site_config(key, value)
            frappe.conf[key] = value


def run() -> dict:
    _write_site_config()
    _ensure_erpnext_setup()
    _ensure_roles()
    _ensure_custom_fields()

    seed_demo = _env("SEED_DEMO_DATA", "true").lower() in {"1", "true", "yes"}
    demo_password = _env("DEMO_PASSWORD")
    requester_email = _env("DEMO_REQUESTER_EMAIL", "requester@example.com")
    approver_email = _env("DEMO_APPROVER_EMAIL", "approver@example.com")

    # The starting administrator is infrastructure, not demo data. It must
    # exist even when SEED_DEMO_DATA=false.
    admin_email = _env("ADMIN_EMAIL", _env("DEMO_ADMIN_EMAIL", "admin@example.com"))
    admin_password = _env("ADMIN_PASSWORD", _env("DEMO_ADMIN_PASSWORD", demo_password))
    if not admin_email:
        raise RuntimeError("ADMIN_EMAIL must not be empty")
    if not admin_password:
        raise RuntimeError("ADMIN_PASSWORD (or DEMO_PASSWORD fallback) must be set")
    _ensure_user(
        admin_email,
        _env("ADMIN_FULL_NAME", "AccessFlow Administrator"),
        ["Access Admin", "Access Requester"],
        admin_password,
        telegram_user_id=_env("ADMIN_TELEGRAM_ID"),
        telegram_chat_id=_env("ADMIN_TELEGRAM_CHAT_ID"),
    )

    if seed_demo:
        _ensure_user(requester_email, "Demo Requester", ["Access Requester"], demo_password)
        _ensure_user(
            approver_email,
            "Demo Approver",
            ["Access Requester", "Access Approver"],
            demo_password,
            telegram_user_id=_env("DEMO_APPROVER_TELEGRAM_ID"),
            telegram_chat_id=_env("DEMO_APPROVER_TELEGRAM_CHAT_ID"),
        )
        _ensure_user(
            "Administrator",
            "Administrator",
            ["Access Admin"],
            None,
        )
    else:
        _log("Demo users and requests disabled (SEED_DEMO_DATA=false)")

    integration_email = _env("ERPNEXT_INTEGRATION_USER", "integration@example.com")
    _ensure_user(
        integration_email,
        "Access Integration",
        ["Access Integration"],
        None,
    )
    _ensure_api_credentials(
        integration_email,
        _env("ERPNEXT_API_KEY"),
        _env("ERPNEXT_API_SECRET"),
    )

    _ensure_services()
    _ensure_report()
    _ensure_access_overview_report()
    _ensure_webhooks()
    # Project/Tasks are part of the first-run demo regardless of whether demo
    # requests/users are seeded; only existing ERPNext users are assigned.
    _ensure_demo_project(admin_email, approver_email, requester_email)
    if seed_demo:
        company = frappe.db.get_value("Company", {}, "name")
        if company:
            _ensure_demo_business_data(company, admin_email)
    _seed_demo_requests(
        requester_email,
        approver_email,
        [code for code, *_ in SERVICES],
    )
    frappe.db.commit()

    summary = {
        "ok": True,
        "requester": requester_email,
        "approver": approver_email,
        "admin": admin_email,
        "integration": integration_email,
        "services": [code for code, *_ in SERVICES],
        "activepieces_webhook_configured": bool(_env("ACTIVEPIECES_WEBHOOK_URL")),
        "demo_data": _env("SEED_DEMO_DATA", "true"),
    }
    _log(json.dumps(summary, ensure_ascii=False))
    return summary
