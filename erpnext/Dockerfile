# syntax=docker/dockerfile:1
FROM frappe/erpnext:v15.128.0

USER root
COPY --chown=frappe:frappe custom_app/access_management /home/frappe/frappe-bench/apps/access_management
COPY --chown=frappe:frappe bootstrap.sh /opt/accessflow/bootstrap.sh
RUN chmod 0755 /opt/accessflow/bootstrap.sh
USER frappe
RUN /home/frappe/frappe-bench/env/bin/pip install --no-cache-dir -e /home/frappe/frappe-bench/apps/access_management
WORKDIR /home/frappe/frappe-bench
