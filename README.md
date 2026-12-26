# muehlbachler: Core Infrastructure

[![Build status](https://img.shields.io/github/actions/workflow/status/muhlba91/muehlbachler-core-infrastructure/pipeline.yml?style=for-the-badge)](https://github.com/muhlba91/muehlbachler-core-infrastructure/actions/workflows/pipeline.yml)
[![License](https://img.shields.io/github/license/muhlba91/muehlbachler-core-infrastructure?style=for-the-badge)](LICENSE.md)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/muhlba91/muehlbachler-core-infrastructure/badge?style=for-the-badge)](https://scorecard.dev/viewer/?uri=github.com/muhlba91/muehlbachler-core-infrastructure)

This repository contains the infrastructure as code (IaC) for the Core Infrastructure using [Pulumi](http://pulumi.com).

> **ℹ️ Info:**
> This repository was previously named `vault` as it initially only contained the Vault deployment.
> There are leftover references to this name in the code, and documentation, which cannot be changed at this point.

---

## Requirements

Go, golangci-lint, Pulumi, and fnox are installed via mise, see [Development](#development).

## Creating the Infrastructure

To create the services, a [Pulumi Stack](https://www.pulumi.com/docs/concepts/stack/) with the correct configuration needs to exists.

The stack can be deployed via (see [Secrets](#secrets)):

```bash
fnox exec -- pulumi up
```

## Destroying the Infrastructure

The entire infrastructure can be destroyed via:

```bash
fnox exec -- pulumi destroy
```

## Secrets

This is a bootstrap repository: it creates Vault and therefore never reads from it. The secrets are read with
[fnox](https://fnox.jdx.dev) from Google Secret Manager (see [`fnox.toml`](fnox.toml)):

- **CI:** Google credentials from workload identity (managed by `github-infrastructure`); a step loads the secrets into
  the job's environment.

- **Locally:** with your Application Default Credentials (`gcloud auth application-default login`):

  ```bash
  fnox exec -- pulumi preview --stack prod
  ```

  Local overrides go into `fnox.local.toml` (gitignored).

The initial bootstrap (what must exist before the first deployment, and how to seed the secrets) is described in
[BOOTSTRAP.md](BOOTSTRAP.md).

---

## Configuration

The following section describes the configuration of the Pulumi Stack and the BGP neighbor files (see [BGP](#bgp)).

***Attention:*** do use [Secrets Encryption](https://www.pulumi.com/docs/concepts/secrets/#:~:text=Pulumi%20never%20sends%20authentication%20secrets,“secrets”%20for%20extra%20protection.) provided by Pulumi for secret values!

### Bucket

```yaml
bucketId: the bucket identifier to store output assets in
backupBucketId: the backup bucket identifier
```

### Google Cloud (GCP)

Flux deployed applications can reference secrets being encrypted with [sops](https://github.com/mozilla/sops).
We need to specify, and allow access to this encryption stored in [Google KMS](https://cloud.google.com/security-key-management).

```yaml
gcp:
  project: the GCP project to create all resources in
  region: the GCP region to create resources in
  encryptionKey: references the sops encryption key
    cryptoKeyId: the CryptoKey identifier
    keyringId: the KeyRing identifier
    location: the location of the key
```

### Network

General configuration about the local network.

```yaml
network:
  name: the Hetzner Cloud network name
  cidr: the CIDR of the internal network
  subnetCidr: the CIDR of the internal network subnet
  dnsSuffix: the DNS suffix for internal DNS entries
  firewallRules: a map containing the firewall rules
    <name>:
      description: the description of the rule
      protocol: the protocol (tcp/udp/icmp/..., optional)
      port: the port or port range
      sourceIps: the source IPs (for inbound rules, optional)
```

### Server

The Hetzner server configuration.

```yaml
server:
  location: the Hetzner Cloud server location
  type: the Hetzner Cloud server type
  ipv4: the IPv4 address of the server
  publicSsh: whether to allow public SSH access
```

> [!IMPORTANT]
> Hetzner does not sell the type `cx22` anymore (since January 2026): the running server is not affected, but a new one needs another type.
> Set `type` to `cx23`, or `cpx22` if it is sold out: both are x86 with 2 vCPUs and 4 GB, `cax11` is ARM and untested.
> The primary IPs are bound to `location`. If Falkenstein (`fsn1`) offers none of them, another location means new addresses: every GRE neighbor must change its tunnel endpoint.

### DNS

```yaml
dns:
  project: the Google Cloud project
  email: the ACME email address
  entries: a map containing the DNS entries to create
    <name>:
      domain: the domain name
      zoneId: the Google Cloud DNS zone identifier
```

### BGP

```yaml
bgp:
  localAsn: the local ASN
  publicNetworks: the public networks to be advertised
    ipv4: a list of IPv4 networks to advertise publicly
    ipv6: a list of IPv6 networks to advertise publicly
  evpn: (required) the EVPN (L3VNI) configuration over the NetBird overlay (requires NetBird, see [NetBird](#netbird))
    vrf: the name of the VRF carrying the L3VNI (e.g. mesh)
    vni: the VXLAN network identifier of the L3VNI, the same on all sites (e.g. 50001)
    table: the kernel routing table of the VRF (e.g. 1001)
    mtu: the MTU of the VXLAN devices: the NetBird client MTU minus 50 bytes VXLAN overhead (e.g. 1370)
    leakNetworks: the networks leaked between the default VRF and the EVPN VRF (the public IPv6 networks are always leaked, the NetBird network range never)
      ipv4: a list of IPv4 networks (e.g. 10.0.0.0/8)
      ipv6: a list of IPv6 networks (e.g. fc00::/7)
    clientNat: the host addresses in the EVPN VRF which the NetBird clients are masqueraded to (see [NetBird](#netbird))
      ipv4: a list of IPv4 host prefixes (e.g. 10.254.0.1/32)
      ipv6: a list of IPv6 host prefixes (e.g. 2001:678:dc0:ff::1/128)
    egress: the Internet egress of the sites for sources of the public networks (optional, disabled if unset)
      maximumPaths: the number of upstream default routes used in parallel (ECMP, optional, default: 2, max. 8)
```

With `egress`, the upstream neighbors provide a default route, used only by the EVPN VRF (the sites), never by the hub.
The providers of the sites drop sources of the public networks (e.g., replies of exposed services): the sites send them to the hub, which forwards them to the upstreams.
It requires `publicNetworks.ipv6`.
Upstreams with the same `localPref` share the traffic, also with AS paths of different length.
The hub announces a default route to the sites only while an upstream provides one. Until FRR has [this fix](https://github.com/FRRouting/frr/pull/23606), the route can stay announced without any upstream if the preferred upstream changed since the start of FRR.

The public networks are only announced while the hub knows a prefix of a site in them. A dead neighbor is detected within 60 seconds.

The external BGP neighbors (eBGP, e.g. over GRE) are not part of the stack configuration: each one is a file `assets/bgp/neighbors/<stack>/<name>.yml`. Copy `assets/templates/bgp-neighbor.yml` to add one.

```yaml
name: the neighbor name, identical to the file name without ".yml"
asn: the ASN
addresses: a list of the neighbor addresses (an empty list keeps the tunnel, but configures no session; optional, default: none)
interfaceName: the name of the GRE interface to the neighbor (must start with "gre-", max. 15 characters; optional without a "gre" block); a neighbor without a "gre" block uses the tunnel of another one by setting its interfaceName, and a name without such a tunnel fails the deployment
enforceFirstAs: whether updates must have the neighbor ASN first in their AS path, false for route servers which leave it out (optional, default: true)
localPref: the local preference of the default route learned from the neighbor: equal values share the traffic (up to `maximumPaths`), the highest wins (optional, default: 100; with egress)
prepend: how often the local ASN is additionally prepended to the announced networks, which makes the neighbor less preferred for incoming traffic (optional, default: 0, max. 10)
gre: the GRE tunnel configuration for this neighbor, if applicable
  remoteIp: the GRE neighbor address
  tunnelIp: the GRE tunnel IP address
  linkLocalIp: the GRE link-local IP address
  type: the type of the GRE network interface, "gre" or "gretap" (optional, default: "gre")
  key: the GRE key of the tunnel, a positive number (optional; peers require it for multiple tunnels to the same endpoint)
  mtu: the MTU of the GRE network interface (optional, default: 1472, max. 1476; 1462 for "gretap" on a 1500 byte path)
```

Unknown keys, keys or list items without a value, float values, further YAML documents, other files than `.yml` (except hidden ones) and a missing or empty stack directory fail the deployment. A `password` is a secret and is rejected in these files.

The `gre-firewall` service protects the GRE interfaces: the host accepts on each of them only BGP from the neighbors with its interfaceName, ICMPv6, and replies. It drops forwarded packets with a source in the public or private (`fc00::/7`) networks: the sites trust both.
Traffic arriving on them is forwarded to the public networks only, and traffic leaving through them needs a source of the public networks.
A GRETAP tunnel can be a shared layer 2 segment (e.g., an exchange).

The site routers are dynamic BGP neighbors (EVPN) from the NetBird network range (`netbird.networkRange`), and need no change of this configuration.
The server uses its NetBird IPv4 address as VXLAN source (VTEP), which is looked up by its peer name (the hostname) once the NetBird client is registered, and exported as `netbird.client.ipv4`: the site routers peer with it.
The client NAT addresses are assigned to the EVPN bridge, and announced into EVPN.

> [!IMPORTANT]
> When the bridge loses its last IPv4 address (e.g., a changed `clientNat` address), the kernel removes the IPv4 routes through it without notifying FRR.
> The EVPN installation therefore resets the EVPN sessions at its end, which installs the routes again (the site routers reconnect within seconds).

> [!IMPORTANT]
> The kernel modules `vrf`, and `vxlan` are only part of `linux-image-extra-virtual`, which is installed on the first installation of FRR:
> for an existing server, install it manually (`apt-get install --no-install-recommends linux-image-extra-virtual`), and load the modules.

> [!IMPORTANT]
> The peer name of the server must be unique in NetBird, otherwise the lookup of the VTEP fails.
> If the NetBird IPv4 address of the server changes (e.g., after the NetBird database is lost), the site routers must be updated with the new address.

### Tailscale

```yaml
tailscale:
  authKey: the Tailscale auth key
```

> [!IMPORTANT]
> The Tailscale auth key must be recreated periodically, if reused due to expiration.

### NetBird

The NetBird server, and a NetBird client on this server are installed by Pulumi (DNS entry `netbird` is required, see [DNS](#dns)).
STUN is only served over IPv4: on clients with IPv6, `netbird status -d` can show it as unavailable, but their connections work.
The `netbird-stun` firewall rule (UDP `3478`) and the `netbird-client` firewall rule (UDP, the same port as `netbird.client.wireguardPort`) must exist, see [Network](#network).
The NetBird client on the server enforces the NetBird access policies on traffic arriving through the overlay: only peers allowed by a policy reach the server (e.g. BGP and VXLAN for the `backbone` group).

The server is the routing peer of the NetBird network `sites` for the NetBird clients (e.g. laptops): its resources are the networks leaked into the EVPN VRF and the public IPv6 networks, and the policy `admins` lets the group `admins` reach them.
The server masquerades the clients to the client NAT addresses (`bgp.evpn.clientNat`), which it announces into EVPN: the sites route the replies back, and new sites appear dynamically through BGP (no change in NetBird).
The members of the groups (`backbone`, `admins`) are managed in NetBird (dashboard or setup keys): Pulumi ignores them.

```yaml
netbird:
  storeEncryptionKey: the base64 encoded 32 byte key encrypting sensitive data in the database (e.g. openssl rand -base64 32)
  admin: the initial owner, created once via the setup API
    name: the display name
    email: the login email
  networkRange: the IPv4 range (CIDR) the peers are addressed from (e.g. 10.253.0.0/16): it must not overlap with other network routed over the overlay
  client: the NetBird client running on this server
    wireguardPort: the fixed WireGuard (UDP) port of the client, must match the netbird-client firewall rule (e.g. 65500)
    mtu: the MTU of the client interface (e.g. 1420: the maximum for WireGuard on a 1500 byte link, 1370 remain for VXLAN on top)
```

> [!IMPORTANT]
> `netbird.storeEncryptionKey` **must stay the same** across restores and full re-bootstraps:
> the restored database cannot be decrypted without the key.
> After a full re-bootstrap with lost Pulumi state, the owner already
> exists in the restored data, so a newly generated password does not apply: reset it in NetBird.

> [!IMPORTANT]
> The Pulumi provider does not know the IPv6 settings of the NetBird account, and every update of the account settings (including the first apply, e.g., a changed `networkRange`) resets them:
> afterwards, add the `All` group to the IPv6 enabled groups again in NetBird, otherwise the peers lose their IPv6 addresses.

> [!IMPORTANT]
> The owner created by the setup endpoint has no domain, so SSO users would each open their own account instead of joining it.
> Directly after the setup, the initialization sets the domain `netbird.selfhosted` (the one hard-coded by the NetBird server), the category `private`, and the primary flag on the owner account.
> This is only done on the first installation: for an existing instance, set `domain`, `domain_category`, and `is_domain_primary_account` of the owner account manually, and restart NetBird.

> [!IMPORTANT]
> If the NetBird database is lost, all clients must be registered again with a new setup key.

---

## Continuous Integration and Automations

- [GitHub Actions](https://docs.github.com/en/actions) are linting, and verifying the code.
- [Renovate Bot](https://github.com/renovatebot/renovate) is updating Go modules, and GitHub Actions.

---

## Development

Tool versions (Go, golangci-lint, Pulumi) are managed with [mise](https://mise.jdx.dev): run `mise trust` and `mise install` once, then use the usual commands (`make ...`, `go test ./...`).
