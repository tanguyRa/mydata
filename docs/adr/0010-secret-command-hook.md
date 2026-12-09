# Secrets through a generic secret command, not a 1Password integration

Passphrase, recovery key, pairing secrets and OAuth client secrets can be supplied by a configured shell command (`op read op://…`, `pass`, the macOS Keychain) instead of prompts. This gives 1Password support without coupling mydata to it. Web UI passkeys and TOTP work with 1Password through standard WebAuthn and TOTP, with no specific code.
