#!/usr/bin/env python3
"""Read MaternalCare service logs from the VPS. Password comes from VPS_PASSWORD."""
import os
import sys

import paramiko

if not os.environ.get('VPS_PASSWORD'):
    sys.exit('missing env var: VPS_PASSWORD')

cmd = sys.argv[1] if len(sys.argv) > 1 else 'systemctl status maternalcare-api --no-pager | head -20'
cli = paramiko.SSHClient()
cli.set_missing_host_key_policy(paramiko.AutoAddPolicy())
cli.connect('169.58.246.126', 20245, 'root', os.environ['VPS_PASSWORD'], timeout=25)
stdin, stdout, stderr = cli.exec_command(cmd, timeout=60)
out = stdout.read().decode('utf-8', 'replace')
err = stderr.read().decode('utf-8', 'replace')
sys.stdout.reconfigure(encoding='utf-8')
print(out)
if err.strip():
    print('--- stderr ---')
    print(err)
cli.close()
