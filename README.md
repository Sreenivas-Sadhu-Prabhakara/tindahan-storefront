# Tindahan Storefront

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, offline tools for micro and small businesses in India and the Philippines.

A one-page storefront for a neighbourhood shop. The owner lists what they sell, with prices and units; a customer browses, builds a basket, and taps a link that opens WhatsApp with the whole order already written out — each line priced, the delivery fee if any, and the total. The customer presses send themselves. The shop gets a clean, structured, priced pick-list instead of a loose chat message that is slow to fulfil and easy to get wrong.

One binary, Go standard library only, no database, no accounts, **no outbound network call of any kind**.

## What it does

- Keeps a **catalog**: each item with a name, the unit it is sold by ("each", "per kg", "per 500g pack"), a price, an optional category and note, and an in-stock switch.
- Keeps a few **shop settings**: shop name, currency (₹ INR or ₱ PHP), the WhatsApp number orders go to, and whether the shop offers pickup, delivery (with a fee), or both, with a smallest-order amount.
- Shows a **storefront** where a customer taps items into a basket, chooses pickup or delivery, and gives their name.
- Prices the basket against the shop's **current** list and builds a **WhatsApp click-to-chat (`wa.me`) link** carrying the structured pick-list. The customer taps it and sends the message from their own WhatsApp.

## Who it's for

Small neighbourhood shops in India and the Philippines taking orders from local customers for pickup or home delivery: sari-sari stores, kirana shops, bakeries, carinderias, small groceries.

## The rules it implements

This tool performs **no statutory calculation** — there is no tax rate, fee, slab or form number in it to go out of date. Two items of regulatory context apply; both are named here with a source and the date it was read. Treat these as pointers, not advice.

| Topic | What the tool does | Source | Read |
|---|---|---|---|
| WhatsApp click-to-chat (`wa.me`) | Builds a link that opens a chat to the shop's number with a pre-filled, URL-encoded message. It is WhatsApp's own click-to-chat feature; it needs **no** WhatsApp Business Solution Provider (BSP) and sends nothing automatically. | [WhatsApp FAQ — Using click to chat](https://faq.whatsapp.com/5913398998672934/) | 2026-12-29 |
| Food handling, if delivering food | Nothing — it only takes orders. Selling/delivering food is subject to **FSSAI** (Food Safety and Standards Act, 2006) in India and **FDA** / local-government sanitary rules in the Philippines. The tool asserts nothing about any shop's compliance. | [FSSAI](https://www.fssai.gov.in/) · [Philippine FDA](https://www.fda.gov.ph/) | 2026-12-29 |

Prices are the **final selling price the owner sets** (the shelf price). The tool computes **no GST/VAT** and prints no tax figure, so the recent Indian and Philippine tax-rate and e-invoicing changes do not apply to anything it outputs.

## How money is handled

- Every amount is an integer count of the smallest unit — **paise** (INR) or **centavos** (PHP) — never a binary float, so sums are exact.
- A line for a loose good = quantity (to thousandths of a unit) × unit price, **rounded half-up** to the nearest coin. Any line rounding touched is marked with `*`.
- A typed price accepts Indian (`1,00,000`) and international (`100,000`) grouping and refuses a decimal comma (`1,50`) rather than reading it as a different number. The one form the tool writes back into an input is a plain `1234.50`, which parses straight back.

## Install and run

Go 1.25 or later. No dependencies outside the standard library.

```sh
# build, then run anywhere
go build -o tindahan-storefront .
./tindahan-storefront

# or run from source
go run .

# pick a port or data file
./tindahan-storefront -addr 127.0.0.1:20444 -data ~/shop.json

# tests
go test ./...
```

Open `http://127.0.0.1:8080/`. It binds to loopback, so it is not reachable from the network unless you change `-addr`. Set the shop name and WhatsApp number under **Shop settings**, add items under **Catalog**, and the **Storefront** tab shows what a customer sees.

### Sharing it

The tool runs on your machine and publishes nothing. To let customers open the storefront, host it where they can reach it (a computer that stays on, or any web host) and share that address. It cannot sync two machines on its own. **Caution:** anyone who can open the page can also open the Catalog and Settings tabs, so a public storefront belongs behind a host that serves only the page to visitors.

## Scope and accuracy — what it does NOT do

- It does **not** send WhatsApp messages. It prepares the order and opens WhatsApp; the customer presses send. Nothing is ever shown as "sent" or "placed" that the person did not send.
- It does **not** receive or store orders. The order goes to the shop's WhatsApp, not back to this program. The only data kept is the catalog, in one local JSON file.
- It does **not** take payment, track stock levels, or confirm availability beyond the owner's in-stock switch.
- It does **not** compute tax, nor make a shop compliant with food-safety or any other rules.
- It cannot sync between devices — there is no server. One browser on one machine is the limit.

Your data stays on your machine. The catalog file is written with owner-only permissions and holds the shop's WhatsApp number; keep it where only you can read it.

## Related Open MSME tools

Other tools for the same kind of shop (don't duplicate these; link out):
[BoliKhata — Voice Credit Ledger](https://sreenivas-sadhu-prabhakara.github.io/bolikhata-voice-ledger/) ·
[MarginMate — Landed Cost](https://sreenivas-sadhu-prabhakara.github.io/marginmate-landed-cost/) ·
[ScanCat — Barcode to Price List](https://sreenivas-sadhu-prabhakara.github.io/scancat-barcode-price-list/) ·
[all Open MSME tools](https://sreenivas-sadhu-prabhakara.github.io/openmsme/).

## License

MIT — see [LICENSE](LICENSE).
