# Eneba Key Marketplace

A marketplace where Customers buy digital game Keys from Sellers' Offers.

## Language

**User**:
A person who has registered with a verified email.
_Avoid_: Account, member

**Customer**:
A **User** who has placed at least one **Order**.
_Avoid_: Buyer, client

**Order**:
A **Customer**'s purchase of one or more **Keys**, which is either pending or paid.
_Avoid_: Purchase, transaction

**Key**:
A single activation code for a game, reserved for an **Order** when it's created and revealed to the **Customer** once the **Order** is paid.
_Avoid_: Code, license

**Invoice**:
The receipt, including the revealed **Keys**, that's emailed to the **Customer** when their **Order** is paid. It's derived from the **Order**, not stored separately, and never edited.
_Avoid_: Bill, receipt
