"""Sets a new password for one existing YakRelay account. Runs on the server as root,
started by Reset-Password.ps1. The password is typed at a hidden prompt and goes only to
Keycloak on loopback: it is not an argument, not logged and not written to a file.
With --sign-out-all, started by Sign-Out-All.ps1, it ends every sign-in instead."""
import getpass
import json
import re
import secrets
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = "http://127.0.0.1:18080/auth"
REALM = "yakrelay"
ADMIN_FILE = "/etc/yakrelay-central/bootstrap.env"
ACCOUNT = re.compile(r"[a-z0-9][a-z0-9._@-]{0,62}")


class Stop(Exception):
    pass


def request(method, path, token=None, body=None, form=None):
    headers, data = {}, None
    if token:
        headers["Authorization"] = "Bearer " + token
    if form is not None:
        data = urllib.parse.urlencode(form).encode()
    elif body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    # No proxy: the request must stay on this computer.
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    with opener.open(req, timeout=30) as r:
        raw = r.read()
    return json.loads(raw) if raw else None


def admin_token():
    values = {}
    with open(ADMIN_FILE, encoding="utf-8") as f:
        for line in f:
            key, sep, value = line.strip().partition("=")
            if sep and not key.startswith("#"):
                if len(value) > 1 and value[0] == value[-1] and value[0] in "\"'":
                    value = value[1:-1]
                values[key] = value
    try:
        return request("POST", "/realms/master/protocol/openid-connect/token", form={
            "grant_type": "password", "client_id": "admin-cli",
            "username": values["KC_BOOTSTRAP_ADMIN_USERNAME"],
            "password": values["KC_BOOTSTRAP_ADMIN_PASSWORD"]})["access_token"]
    except KeyError:
        raise Stop("the Keycloak administrator settings are incomplete") from None
    except urllib.error.HTTPError as e:
        raise Stop(f"Keycloak refused the administrator sign-in (HTTP {e.code})") from None


def generated():
    # Letters and digits that are easy to tell apart, in groups: about 98 random bits.
    return "-".join("".join(secrets.choice("abcdefghjkmnpqrstuvwxyz23456789") for _ in range(5)) for _ in range(4))


def read_password():
    """Returns the password and whether it was generated here."""
    while True:
        first = getpass.getpass("Press Enter to get a new random password, or type one (hidden): ")
        if not first:
            return generated(), True
        if not all(" " <= c <= "~" for c in first):
            print("The password has characters outside English letters, digits and symbols. "
                  "Check the keyboard language and try again.")
            continue
        if getpass.getpass("The same password again: ") == first:
            return first, False
        print("The two passwords are different. Try again.")


def reset(account):
    if not ACCOUNT.fullmatch(account):
        raise Stop("invalid account name")
    query = urllib.parse.urlencode({"username": account, "exact": "true"})
    found = [u for u in request("GET", f"/admin/realms/{REALM}/users?{query}", admin_token())
             if u.get("username") == account]
    if len(found) != 1:
        raise Stop(f"there is no account named {account}")
    policy = request("GET", f"/admin/realms/{REALM}", admin_token()).get("passwordPolicy")
    print(f"Account: {account}")
    if policy:
        print(f"Password rule on the server: {policy}")
    while True:
        password, random = read_password()
        try:
            # A new token each time: the previous one may expire while the user types.
            request("PUT", f"/admin/realms/{REALM}/users/{found[0]['id']}/reset-password", admin_token(),
                    body={"type": "password", "value": password, "temporary": False})
            break
        except urllib.error.HTTPError as e:
            if e.code != 400:
                raise Stop(f"Keycloak did not accept the change (HTTP {e.code})") from None
            print("Keycloak rejected this password because it does not meet the rule. Try again.")
    print(f"DONE: the password of {account} was changed. The old password no longer works.")
    if random:
        print(f"\nNew password: {password}\nIt is shown only here, once. Copy it before closing this window.")


def sign_out_all():
    request("POST", f"/admin/realms/{REALM}/logout-all", admin_token(), body={})
    print("DONE: every user was signed out and has to sign in again. Accounts and passwords did not change.")


def main():
    if sys.argv[1:] == ["--sign-out-all"]:
        try:
            sign_out_all()
            return 0
        except Stop as e:
            print(f"FAILED: {e}. Nobody was signed out.")
        except (OSError, ValueError) as e:
            print(f"FAILED: {type(e).__name__} {getattr(e, 'code', '')}. Run Login-Status and try again.")
        return 1
    try:
        if len(sys.argv) != 2:
            raise Stop("an account name is required")
        reset(sys.argv[1])
        return 0
    except Stop as e:
        print(f"FAILED: {e}. The password was not changed.")
    except (KeyboardInterrupt, EOFError):
        print("\nCancelled. The password was not changed.")
    except (OSError, ValueError) as e:
        print(f"FAILED: {type(e).__name__}. The result is unknown if a password was already entered.")
    return 1


if __name__ == "__main__":
    sys.exit(main())
