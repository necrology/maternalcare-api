#!/usr/bin/env python3
"""
MaternalCare — web-only deployment helper.

Uploads the existing Next.js standalone bundle and restarts the web service.
Credentials are read from environment variables; nothing is hard-coded.

Required environment variables:
    VPS_PASSWORD      SSH password for the VPS root user
Optional (with defaults):
    VPS_HOST          default: 169.58.246.126
    VPS_PORT          default: 20245
    VPS_USER          default: root

Usage:
    VPS_PASSWORD=... python scripts/deploy-web.py
"""
import os
import sys
import tarfile
import time

import paramiko

if not os.environ.get('VPS_PASSWORD'):
    sys.exit('missing env var: VPS_PASSWORD')

HOST = os.environ.get('VPS_HOST', '169.58.246.126')
PORT = int(os.environ.get('VPS_PORT', '20245'))
USER = os.environ.get('VPS_USER', 'root')
PASSWORD = os.environ['VPS_PASSWORD']

API_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WEB_DIR = os.path.abspath(os.path.join(API_DIR, '..', '..', 'next', 'maternalcare'))


def main() -> None:
    sys.stdout.reconfigure(encoding='utf-8')

    standalone = os.path.join(WEB_DIR, '.next', 'standalone')
    if not os.path.isdir(standalone):
        sys.exit('missing .next/standalone — run `npm run build` first')

    print('[1] Packaging standalone bundle')
    # Next.js standalone output does not include static assets or public/;
    # both must be copied in before packaging.
    import shutil
    src_static = os.path.join(WEB_DIR, '.next', 'static')
    dst_static = os.path.join(standalone, '.next', 'static')
    if os.path.isdir(src_static):
        shutil.rmtree(dst_static, ignore_errors=True)
        shutil.copytree(src_static, dst_static)
    src_public = os.path.join(WEB_DIR, 'public')
    dst_public = os.path.join(standalone, 'public')
    if os.path.isdir(src_public):
        shutil.rmtree(dst_public, ignore_errors=True)
        shutil.copytree(src_public, dst_public)

    tarball = os.path.join(WEB_DIR, 'web-standalone.tar.gz')
    with tarfile.open(tarball, 'w:gz') as tar:
        tar.add(standalone, arcname='web')
    print(f'  {os.path.getsize(tarball)//1024//1024} MB')

    print('[2] Connecting to VPS')
    cli = paramiko.SSHClient()
    cli.set_missing_host_key_policy(paramiko.AutoAddPolicy())
    cli.connect(HOST, PORT, USER, PASSWORD, timeout=25)

    def run(cmd: str, t: int = 180):
        _, o, e = cli.exec_command(cmd, timeout=t)
        return (o.read().decode('utf-8', 'replace').strip(),
                e.read().decode('utf-8', 'replace').strip())

    print('  connected')

    print('[3] Uploading web bundle')
    sftp = cli.open_sftp()
    sftp.put(tarball, '/tmp/web-standalone.tar.gz')
    sftp.close()
    run('rm -rf /opt/maternalcare/web && mkdir -p /opt/maternalcare/web && '
        'tar xzf /tmp/web-standalone.tar.gz -C /opt/maternalcare')
    run('systemctl restart maternalcare-web')
    time.sleep(5)
    print(f"  web: {run('systemctl is-active maternalcare-web')[0]}")

    print('[4] Reloading nginx')
    o, _ = run('nginx -t 2>&1')
    if 'successful' in o:
        run('systemctl reload nginx')
        print('  reloaded')
    else:
        print(f'  config error, not reloading:\n{o}')

    print('[5] Verifying')
    for label, url in [
        ('api /health', 'http://127.0.0.1:8090/health'),
        ('web /auth/login', 'http://127.0.0.1:3010/auth/login'),
        ('web /dashboard', 'http://127.0.0.1:3010/dashboard'),
        ('web /monitoring', 'http://127.0.0.1:3010/monitoring'),
    ]:
        code, _ = run(f'curl -s -o /dev/null -w "%{{http_code}}" --max-time 8 "{url}"')
        print(f'  {label}: HTTP {code}')

    cli.close()
    print('\nDone.')


if __name__ == '__main__':
    main()
