# AutoGrocery

AutoGrocery is a small personal tool, written in Go, that keeps track of my own grocery spending. It collects my purchase receipts from a few Spanish supermarkets and records them in a Google Sheet that I own.

It runs unattended on a Raspberry Pi in my home, once a day. It is a single-user application: it is built for, and only ever used by, its developer, with the developer's own Google account.

## What it does

- Reads grocery receipts that arrive by email in my own Gmail account (PDF and image attachments).
- Reads the one-time verification codes that some retailers email me when I sign in to my own accounts with them, and permanently deletes those verification emails once the code has been used.
- Extracts the purchase details (store, date, items, prices), skips entries that are already recorded, and writes the rest to a single Google Sheet in my own Google Drive so I can see my spending over time.

## Why it asks for Google access

To do the above, the app requests the following access to my own Google account:

- **Gmail:** to find and read receipt emails, their attachments, and retailer verification-code emails, and to permanently delete the verification-code emails after they have been read. The app does not send email, and it does not delete or modify any other messages.
- **Google Sheets:** to read and write one spreadsheet that I own, where the extracted receipt data is stored.

The app does not access any other Google service or any other person's data.

## Privacy

See the [Privacy Policy](privacy.md) for details on how data is handled.

## Source code

The source code is available at [github.com/GRsni/AutoGrocery](https://github.com/GRsni/AutoGrocery).

## Contact

Questions about this project: **u4an7guf3@mozmail.com**