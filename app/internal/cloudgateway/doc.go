// Package cloudgateway implements the isolated HTTP Cloud BECMaster Sync Gateway (/api/cloud/v1/*)
// executed by cmd/vpro-sync. It verifies VPro Account Ed25519 access tokens using only the public
// key (zero signing private key), enforces live read-only auth.users role and disabled checks,
// applies unbypassable fail-closed BC CDC Red/Blue rare-plant coordinate truncation for non-custodians,
// and streams VP08 SQLite subsets and staging submissions over HTTPS.
package cloudgateway
