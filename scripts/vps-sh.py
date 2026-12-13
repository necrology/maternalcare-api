#!/usr/bin/env python3
"""Run a local shell script on the VPS via bash -s. Password comes from VPS_PASSWORD."""
import os
import sys

import paramiko

if not os.environ.get('VPS_PASSWORD'):
    sys.exit('missing env var: VPS_PASSWORD')
if len(sys.argv) < 2:
    sys.exit('usage: vps-sh.py <local-script.sh>')

with open(sys.argv[1], 'r', encoding='utf-8') as fh:
    script = fh.read()

cli = paramiko.SSHClient()
cli.set_missing_host_key_policy(paramiko.AutoAddPolicy())
cli.connect('169.58.246.126', 20245, 'root', os.environ['VPS_PASSWORD'], timeout=25)
stdin, stdout, stderr = cli.exec_command('bash -s', timeout=180)
stdin.write(script)
stdin.channel.shutdown_write()
out = stdout.read().decode('utf-8', 'replace')
err = stderr.read().decode('utf-8', 'replace')
sys.stdout.reconfigure(encoding='utf-8')
print(out)
if err.strip():
    print('--- stderr ---')
    print(err)
cli.close()
