# WireGuard as the only transport; the VPS is a hub, not a public endpoint

All device and browser traffic goes over a WireGuard network. mydata does not expose anything publicly and does not implement NAT traversal; it authenticates devices with their own keypairs on top. A VPS acts as the WireGuard hub (public IP for when home is behind NAT), hosts the static web UI, and may also be a trusted or untrusted replica. P2P transport may replace this later, which is why device identity is per-device keys rather than network position.
