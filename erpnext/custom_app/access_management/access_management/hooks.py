app_name = "access_management"
app_title = "Access Management"
app_publisher = "AccessFlow"
app_description = "Access request lifecycle, server-side decisions and Telegram integration"
app_email = "engineering@example.com"
app_license = "MIT"
app_version = "1.0.0"

# The app has no desk assets of its own; ERPNext's build pipeline still needs
# a valid app entry. Keep this list explicit.
app_include_css = []
app_include_js = []

# Server-side permission rules. The query condition is what makes "approver
# sees only assigned requests" work in list views and reports; has_permission
# covers single-document access.
permission_query_conditions = {
    "Access Request": "access_management.permissions.access_request_query",
}

has_permission = {
    "Access Request": "access_management.permissions.access_request_has_permission",
}

# Keep the scheduler minimal: the Go services own retries and reconciliation.
# ERPNext only needs its normal queue workers.
scheduler_events = {}
