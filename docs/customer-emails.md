# Customer emails

Shopify sends these emails, from the store's templates (Settings → Notifications → Customer notifications).
Plant Stock can't edit the templates, and keeps no customer emails: it adds the data they need to the Shopify
order, and triggers some of them. The wording follows ASD-STE100 (short sentences, one instruction each).

| Step | Shopify template | Who triggers it |
|---|---|---|
| Order received, with receipt | Order confirmation | Shopify, at checkout |
| Order ready, with PIN and pickup time | Ready for local pickup | Plant Stock, when staff mark the order ready |
| Pickup time changed | Order invoice | Plant Stock, when the customer (My pickup) or staff (Orders) move it |
| Order cancelled | Order cancelled | Shopify, when the order is cancelled on My pickup; or in Shopify's admin, if staff leave "notify customer" on |

Nothing is sent when an order is picked up.

## Setting up the templates

First set the logo in Settings → Notifications → Customize email templates, and check the sender email there:
customers are told to reply to it. Then, for each template, choose **Edit code**:

1. **Ready for local pickup**: replace all the code with
   [`ready-for-pickup.liquid`](customer-emails/ready-for-pickup.liquid). Put the real pickup address where it
   says `PUT YOUR PICKUP ADDRESS HERE`.
2. **Order invoice**: keep Shopify's code. Paste
   [`order-invoice-top.liquid`](customer-emails/order-invoice-top.liquid) above its first line, and add
   `{% endif %}` below its last line. Invoices staff send themselves still look as they did.
3. **Order confirmation**: keep Shopify's code (it's the receipt). Replace its introduction, the sentence under
   the title, with [`order-confirmation-part.liquid`](customer-emails/order-confirmation-part.liquid).
4. **Order cancelled**: the same, with
   [`order-cancelled-part.liquid`](customer-emails/order-cancelled-part.liquid).

The templates link to Root Access HTX's My pickup page; another nursery puts its own address there.

## What the templates use

Email templates don't name the order: it's `{{ name }}`, not `{{ order.name }}`
([Shopify's reference](https://help.shopify.com/en/manual/fulfillment/setup/notifications/email-variables)).

- `metafields.plant_stock.locker_code`: the 4-digit PIN, on the order once it's marked ready.
- `attributes["Pickup date"]` (`2026-10-27`) and `attributes["Pickup window"]`: kept up to date when the time changes.
  The templates add `12:00` before formatting the date, so a time zone can't shift it to the day before.
- `custom_message`, in the pickup-changed email only: "Your pickup time changed. Your new pickup time is …". The
  Order invoice template looks for its first sentence, so change it together with `pickupChangedMessage` in
  `backend/internal/shopify/mypickup.go`.

## Check with a real test order

Shopify's preview uses a made-up order (#9999) with no PIN or time slot, so it shows the backup lines ("Reply to
this email to get your PIN"). Only a real order marked ready in Plant Stock shows them.

Shopify's reference doesn't say that Order invoice receives `custom_message`, or how that email behaves for an
order that's already paid. So before relying on them, place a test order with your own email, then:

1. Change its pickup time on My pickup: the email shows the new date and time slot, and doesn't look like a bill.
2. Mark it ready in Plant Stock: the email shows the PIN, date and time slot.
3. Change the time again: the email also shows the PIN.
4. Cancel it: the cancelled email arrives.

## Limits

- A second "ready" email isn't sent if staff mark an order not ready and then ready again: Shopify already
  marked it prepared.
- Several changes close together may send one email, for the latest time, or one each.
