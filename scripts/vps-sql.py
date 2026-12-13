#!/usr/bin/env python3
"""Run a local .sql file against the MaternalCare Postgres on the VPS.

Usage:
    VPS_PASSWORD=... python scripts/vps-sql.py path/to/file.sql

The SQL file is piped over stdin into `docker exec -i maternalcare-db psql`,
so no quoting layer can mangle it. Password comes from VPS_PASSWORD only.
"""
import os
import sys

import paramiko

if not os.environ.get('VPS_PASSWORD'):
    sys.exit('missing env var: VPS_PASSWORD')

if len(sys.argv) < 2:
    sys.exit('usage: vps-sql.py <file.sql>')

with open(sys.argv[1], 'r', encoding='utf-8') as fh:
    sql = fh.read()

cli = paramiko.SSHClient()
cli.set_missing_host_key_policy(paramiko.AutoAddPolicy())
cli.connect('169.58.246.126', 20245, 'root', os.environ['VPS_PASSWORD'], timeout=25)
stdin, stdout, stderr = cli.exec_command(
    'docker exec -i maternalcare-db psql -U maternalcare -d maternalcare -P pager=off',
    timeout=120,
)
stdin.write(sql)
stdin.channel.shutdown_write()
out = stdout.read().decode('utf-8', 'replace')
err = stderr.read().decode('utf-8', 'replace')
sys.stdout.reconfigure(encoding='utf-8')
print(out)
if err.strip():
    print('--- stderr ---')
    print(err)
cli.close()
