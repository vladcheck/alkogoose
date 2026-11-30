# AlkoGoose

Neighborhood alcohol shop: curated assortment, vibe-driven recommendations, cart checkout, delivery orders, and provider payments.

## Language

### People

**User**:
An account that signs in; either a buyer or an admin.
_Avoid_: Customer, Client, Account

**Profile**:
A user's public face: name, birthdate, and avatar.
_Avoid_: Account details, Settings

**Address**:
A saved delivery destination belonging to a user.
_Avoid_: Location, Shipment address

**Age verification**:
Derived majority status (18+) computed from birthdate, never set directly.
_Avoid_: Age flag, Adult check

### Assortment

**Product**:
One sellable drink with a unique article code, kind, brand, strength, volume, and price.
_Avoid_: Item, Catalog entry, SKU (the code, not the thing)

**Product kind**:
The drink family: wine, beer, spirits, liqueur, champagne, or cider.
_Avoid_: Category, Type

**Product tag**:
A free label attached to a product for search and vibe matching.
_Avoid_: Label, Keyword

**Occasion**:
A named drinking situation (e.g. date night) used to steer recommendations.
_Avoid_: Event, Mood tag

### Storefront

**Shop**:
One physical place that holds alcohol in stock; a purchase always happens at exactly one shop.
_Avoid_: Store

**Stock**:
On-hand units of a product at one shop; only a successful payment subtracts from it.
_Avoid_: Availability, Inventory

**Catalog**:
The buyer-facing view of the assortment: cards for browsing, details for deciding.
_Avoid_: Assortment, Product list

**Product card**:
The compact face of a product in listings and recommendations: name, price, photo, availability.
_Avoid_: Tile, Preview

**Listing**:
A filtered, paged shelf of product cards (by kind, brand, price, strength, or search text).
_Avoid_: Search results, Grid

### Cart and order

**Cart**:
One user's current pick list at one picked shop; exactly one per user, emptied at order creation and wiped on shop switch.
_Avoid_: Basket, Trolley

**Cart line**:
One product plus quantity in a cart; priced at the current price.
_Avoid_: Cart entry, Position

**Order**:
A placed purchase at one shop: frozen product lines with prices, the shop's address snapshot, and a pickup time slot.
_Avoid_: Purchase, Transaction, Checkout

**Order line**:
One frozen line inside an order; keeps the name and price from placement time even if the product later changes.
_Avoid_: Order entry, Snapshot

**Delivery slot**:
The promised pickup window attached to an order.
_Avoid_: Time window, Slot time

**Order cancellation**:
Buyer termination of a whole order; impossible once it is paid or on its way — then only an admin refund helps.
_Avoid_: Revoke, Void, Partial cancel (not possible: cancellation is always whole-order)

### Payment

**Payment**:
The money side of exactly one order: amount, provider, and status.
_Avoid_: Transaction, Charge, Bill

**Payment status**:
Where the money stands: pending, succeeded, failed, refunded, or partially refunded.
_Avoid_: Payment state, Transaction status

**Refund**:
An admin return of money for a succeeded payment; full when no amount is given, partial otherwise.
_Avoid_: Reversal, Chargeback, Cancel (cancellation never moves money by itself)

### Media

**Media**:
A user-owned uploaded file with a pending-to-confirmed lifecycle; product photos and avatars reference it.
_Avoid_: Upload (the act), File, Image, Photo (a use of media, not media itself)

### Vibe recommendations

**Vibe**:
A free-text description of what the buyer wants, optionally narrowed by occasions, kinds, and budget.
_Avoid_: Mood, Query, Prompt

**Recommendation**:
One suggested product for a vibe: the card, a match score, and a human-readable reason.
_Avoid_: Suggestion, Pick, Result

**Recommendation feedback**:
A 1–5 rating of one recommended product, tied to the recommendation request.
_Avoid_: Review, Vote, Like

**Budget tier**:
A coarse price appetite for recommendations: low, mid, or high.
_Avoid_: Price level, Budget class

### Shared

**Money**:
An amount in minor units plus a currency code.
_Avoid_: Price (a use of money), Total, Sum
