#!/usr/bin/env python3

import argparse
from getpass import getpass
import os
from pathlib import Path
import subprocess
import sys
from urllib.parse import quote, urlencode, urlunsplit


PROJECT_ROOT = Path(__file__).resolve().parent.parent


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Apply pending Sweet Life database migrations without Vercel."
    )
    parser.add_argument("--host", required=True, help="PostgreSQL host or IP address")
    parser.add_argument("--database", required=True, help="Target database name")
    parser.add_argument("--user", required=True, help="PostgreSQL login role")
    parser.add_argument("--port", type=int, default=5432, help="PostgreSQL port")
    parser.add_argument(
        "--sslmode",
        choices=("disable", "require", "verify-ca", "verify-full"),
        default="require",
        help="PostgreSQL SSL mode (default: require)",
    )
    args = parser.parse_args()

    host = args.host.strip()
    database = args.database.strip()
    username = args.user.strip()
    if not host or not database or not username:
        parser.error("host, database, and user must not be blank")
    if any(character in host for character in "/?#@"):
        parser.error("host must be a hostname or IP address, not a URL")
    if not 1 <= args.port <= 65535:
        parser.error("port must be between 1 and 65535")

    print(f"Migration target: {username}@{host}:{args.port}/{database}")
    if input(f"Type '{database}' to apply pending migrations: ") != database:
        print("Migration cancelled.", file=sys.stderr)
        return 1

    password = getpass("PostgreSQL password: ")
    if not password:
        print("A database password is required.", file=sys.stderr)
        return 2

    authority_host = f"[{host}]" if ":" in host and not host.startswith("[") else host
    authority = f"{quote(username, safe='')}:{quote(password, safe='')}@{authority_host}:{args.port}"
    database_path = "/" + quote(database, safe="")
    query = urlencode({"sslmode": args.sslmode})
    database_url = urlunsplit(("postgres", authority, database_path, query, ""))

    environment = os.environ.copy()
    environment["DATABASE_URL"] = database_url
    result = subprocess.run(
        ["go", "run", "./apps/api/cmd/migrate"],
        cwd=PROJECT_ROOT,
        env=environment,
        check=False,
    )
    return result.returncode


if __name__ == "__main__":
    raise SystemExit(main())
