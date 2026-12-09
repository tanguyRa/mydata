# Roadmap

The full requirements are in [PRD.md](PRD.md); vocabulary in [CONTEXT.md](../CONTEXT.md); decisions in [adr/](adr/).

Each milestone is cut into tracer-bullet tickets with `/to-tickets`, one milestone at a time. The first M1 ticket builds the e2e acceptance harness (ADR-0001).

| | Milestone | Demo | Status |
|---|---|---|---|
| M1 | Single-node core | Import a folder on one main storage via the CLI; find, tag, edit, version, trash and restore items; search inside text files. | Ticketed: [issues/m1](issues/m1/README.md) |
| M2 | Gmail connector | Connect Gmail; the whole mailbox lands as items with threads, attachments and labels; new mail appears within minutes. | |
| M3 | Multi-device | Pair a second main storage and a CLI access point; writes on any of them, including offline ones, converge everywhere. | |
| M4 | Encryption | Set a passphrase; an untrusted replica holds only ciphertext; trusted replicas unlock automatically or manually. | |
| M5 | Lifecycle | Trash and old versions age into monthly trash archives and expire; user archive by event-date year; restore; global purge. | |
| M6 | Web UI | Log in over WireGuard with a passkey; search, view rendered md/csv, edit, diff, see status and alerts. | |

On-disk formats (chunk IDs, chunk container, encryption envelope, operation encoding) are fixed during M1, before M2 ingests a real mailbox.
