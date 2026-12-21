# Integrating the affiliate service

Products report facts. They do not compute commission. Billing reports money. The service decides the lines, holds, fraud and payouts.

Public base: `https://api.stawi.org`. Tracking links live at `/affiliate/go/{code}` and are owned by this service. They are not the redirect service (`/redirect/r/{slug}`).

## 1. Capture snippet

```html
<script src="https://api.stawi.org/affiliate/sdk/aff.js" data-program="stawicv" data-partition="PARTITION" async></script>
```

On load, `aff.js` reads `?aff_click=` (from a tracking link) or `?ref=` (a typed code). A `?ref=` calls `POST /affiliate/touch`, stores the returned click id in the first-party cookie `stawi_aff` (SameSite=Lax, 30 days) and `localStorage`, then strips the parameter. `window.stawiAff.clickId()` is what the signup form sends to your backend.

The cookie is set on the product's own host, so third-party cookie blocking does not apply. The script and the beacon are served with `Access-Control-Allow-Origin: *`.

## 2. Share widget

```html
<script src="https://api.stawi.org/affiliate/sdk/widgets.js" data-accent="#146356"></script>
<stawi-affiliate-share code="k7Qx" destination="https://stawicv.com" accent="#146356"></stawi-affiliate-share>
```

The element shows the tracking link, a copy button, a share action and a QR code. `accent` (or `data-accent`) is the only theme knob.

## 3. Embeddable dashboard

```html
<stawi-affiliate-dashboard token="USER_ACCESS_TOKEN" program="stawicv" accent="#146356"></stawi-affiliate-dashboard>
```

This mounts an iframe of `/affiliate/embed/dashboard.html` and passes the token with `postMessage`. The page lists the same commission rows payouts use: status, hold reason, release time, plan version, fired fraud rules, and an Appeal button (`OpenDispute`). Referred people are shown as a stable alias (`R-7F3K`), never by name, email or phone.

## 4. Join widget

```html
<stawi-affiliate-join program="stawicv" token="USER_ACCESS_TOKEN" accent="#146356"></stawi-affiliate-join>
```

Individuals and businesses can both enroll. The response includes the typed referral code.

## 5. Go backend

```go
import aff "github.com/antinvestor/service-affiliate/sdk/go"

client := aff.New(aff.Config{
    BaseURL:   "https://api.stawi.org",
    Program:   "stawicv",
    Partition: partitionID,
    Tenant:    tenantID,
    HTTP:      httpClient, // timeout set once, on this client
})

err := client.AttachProfile(ctx, aff.Attach{
    ProfileID: profileID,
    ClickID:   req.ClickID,      // cookie stawi_aff
    Coupon:    req.ReferralCode, // optional typed code
})

err = client.RecordConversion(ctx, aff.Conversion{
    Key:       "stawicv:job.first_posted:" + workspaceID,
    Type:      "job.first_posted",
    ProfileID: ownerProfileID,
    At:        time.Now().UTC(),
    Evidence:  []aff.Ref{{System: "opportunities.job", Ref: jobID}},
})
```

`CreateLink` mints a tracking link for the signed-in affiliate. A referral code is not a billing discount unless the program sets `billing_discount: true` (off by default).

## 6. Mobile

Android: send store traffic to Play with `referrer=aff_click%3Datc_…`. On first open, read the Play Install Referrer and pass the click id to `AttachProfile`.

```kotlin
val referrer = referrerClient.installReferrer.installReferrer // "aff_click=atc_…"
val clickId = Uri.parse("https://local/?" + referrer).getQueryParameter("aff_click")
```

iOS: a universal link opens the app with `aff_click` when it is installed. A fresh install has no referrer, so signup offers a referral-code field, prefilled when the app was opened from a link.

```swift
if let id = URLComponents(url: url, resolvingAgainstBaseURL: false)?
    .queryItems?.first(where: { $0.name == "aff_click" })?.value {
    store(id) // 30 days, same window as the web cookie
}
```

`sdk/mobile` parses either string in Go for a backend that receives the referrer from the app. There is no fingerprinting.

## Billing

The service subscribes to the billing fan-out. Configure the URIs:

- `BILLING_INVOICE_PAID_URI` — `billing.invoice.paid` (`InvoicePaid` on service-payment main, plus optional `profile_id`, `subscription_id`, `plan_id`, `payment_route`)
- `BILLING_CREDIT_NOTE_URI` — `billing.credit_note.issued`
- `BILLING_SUBSCRIPTION_LIFECYCLE_URI` — `subscription.lifecycle`

`outcome=layaway_fee` is ignored. The commission base is amount minus tax.
