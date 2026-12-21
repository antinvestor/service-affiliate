# service-affiliate

Shared affiliate service for Stawi and antinvestor products. Products report facts, billing reports money, and this service decides commissions, fraud, evidence and payouts.

- Connect API: `affiliate.v1` (`proto/affiliate/v1`)
- Tracking links: `https://api.stawi.org/affiliate/go/{code}`
- Drop-in widgets: `https://api.stawi.org/affiliate/sdk/aff.js` and `widgets.js`
- Go client: `github.com/antinvestor/service-affiliate/sdk/go`

Integration snippets are in [docs/integration.md](docs/integration.md). Decisions that differ from the design page are in [docs/DESIGN.md](docs/DESIGN.md).

```bash
go test ./...
```

Setup (`DO_SETUP=true` or `setup`) migrates, registers permissions, syncs notification templates, Trustage workflows and embedded programs. The runtime serves connect, the tracking edge and the billing consumers. Periodic work is Trustage, not an in-process timer.
