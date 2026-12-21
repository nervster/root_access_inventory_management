# Customer emails

Shopify sends these emails, from the store's templates (Settings → Notifications). Plant Stock cannot edit
the templates. It adds the data they need and triggers the "ready" email. Paste the wording below into the
templates, with the logo from the theme (the Shopify template editor already shows the store logo and name
from Settings → Notifications → Customize), and the store's contact email as the sender.

| Step | Shopify template | Who triggers it |
|---|---|---|
| Order received, with receipt | Order confirmation | Shopify, at checkout |
| Order ready, with PIN and pickup time | Ready for local pickup | Plant Stock, when staff mark the order ready |
| Order changed (customer moved the pickup time) | Order edited / none by default | Not sent yet: see below |
| Order cancelled | Order cancelled | Shopify, when the order is cancelled |

## What Plant Stock puts on the Shopify order
- Metafield `plant_stock.locker_code`: the 4-digit PIN for the locker.
- Metafield `plant_stock.lookup_url`: `https://rootaccesshtx.com/pages/my-pickup`.
- Order attributes `Pickup date` and `Pickup window` (kept up to date when the time changes).

In the template use `{{ order.metafields.plant_stock.locker_code.value }}`,
`{{ order.metafields.plant_stock.lookup_url.value }}` and `{{ order.attributes['Pickup date'] }}`,
`{{ order.attributes['Pickup window'] }}`. Check these names in the Shopify template editor: the editor
shows an error if one is wrong.

## Wording for "Ready for local pickup" (ASD-STE100 style)
> **Your plants are ready.**
> Order {{ order.name }}
>
> Pick up your plants on **{{ order.attributes['Pickup date'] }}**, in this time slot: **{{ order.attributes['Pickup window'] }}**.
>
> **How to pick up**
> 1. Go to the pickup box.
> 2. Enter your PIN: **{{ order.metafields.plant_stock.locker_code.value }}**.
> 3. Open the door and take your plants.
> 4. Close the door.
>
> Do not share your PIN.
>
> To see your order, change your pickup time, or cancel, go to {{ order.metafields.plant_stock.lookup_url.value }}.
> If you have a question, reply to this email.

## Wording for "Order confirmation"
> **We got your order.**
> Order {{ order.name }}. Your receipt is below.
> We will send you an email when your plants are ready. The email will show your PIN and how to pick up.
> To see your order or change your pickup time, go to https://rootaccesshtx.com/pages/my-pickup.

## Not sent yet
- **Change email.** Shopify has no template that is sent when an order's attributes change, and Plant Stock
  keeps no customer email, so there is no automatic "pickup time changed" email. Options: use a Shopify Flow
  workflow (not in this change), or have the My pickup page tell the customer the new time on screen.
- **A second "ready" email** is not sent if staff mark an order not ready and then ready again: Shopify
  already marked it prepared.
