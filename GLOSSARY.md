# Eneba Key Marketplace

A marketplace where Customers buy digital game Keys from Sellers' Offers.

## Language

**User**:
A person who has registered with a verified email.
_Avoid_: Account, member

**Customer**:
A **User** who has placed at least one **Order**.
_Avoid_: Buyer, client

**Product**:
Something sold in the marketplace for one platform and one region, such as a game or a gift card. The same game for Steam and for Xbox is two Products.
_Avoid_: Item, listing

**Seller**:
A shop that sells **Keys** through its **Offers**, with a rating buyers can compare.
_Avoid_: Vendor, merchant

**Offer**:
One **Seller**'s price for a **Product**. A Seller has at most one Offer per Product.
_Avoid_: Listing

**Catalog**:
All **Products** a visitor can buy right now, meaning those with at least one active **Offer** that has an **Available key**.
_Avoid_: Store, inventory

**Best seller**:
A **Product** in the **Catalog** ranked by how many of its **Keys** were sold in the last 30 days.
_Avoid_: Popular product, top product

**Deal**:
A **Product** in the **Catalog** whose cheapest available **Offer** is below its list price. A bigger discount makes a better Deal; a low price alone doesn't make one.
_Avoid_: Sale, promotion

**Banner**:
A promotional picture on the homepage that links to a page of the marketplace, shown only between its start and end dates if it has them.
_Avoid_: Ad, slide

**Cart**:
The **Offers** a **User** intends to buy, with a quantity for each. It reserves no **Keys** and fixes no prices.
_Avoid_: Basket, bag

**Guest cart**:
A cart kept in a visitor's browser before they log in, merged into the **User**'s **Cart** when they do.
_Avoid_: Anonymous cart, local cart

**Order**:
A **Customer**'s purchase of one or more **Keys**. It is pending until it's paid, fails if it isn't paid before its **Reservation** ends, and is cancelled if the payment is declined.
_Avoid_: Purchase, transaction

**Reservation**:
A 15-minute hold on the **Keys** of a pending **Order**, so nobody else can buy them.
_Avoid_: Lock, booking

**Key**:
A single activation code for a **Product**, reserved for an **Order** when it's created and revealed to the **Customer** once the **Order** is paid.
_Avoid_: Code, license

**Available key**:
A **Key** that can be bought now: it's neither sold nor held by a reservation that is still running.
_Avoid_: Stock, free key

**Invoice**:
The receipt, including the revealed **Keys**, that's emailed to the **Customer** when their **Order** is paid. It's derived from the **Order**, not stored separately, and never edited.
_Avoid_: Bill, receipt
