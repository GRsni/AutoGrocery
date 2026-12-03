# AutoGrocery Privacy Policy

_Last updated: December 3, 2026_

AutoGrocery ("the app") is a personal, single-user tool developed and used by one individual, [GRsni](https://github.com/GRsni), to track their own grocery spending. It is not offered to the public and has no other users.

## Data the app accesses

When the developer authorizes the app with their own Google account, the app can access:

- **Gmail messages and attachments:** receipt emails from supermarkets (including PDF and image attachments), and verification-code emails sent by retailers when the developer signs in to their own retailer accounts. The app permanently deletes the verification-code emails once they have been read. It does not send email, and it does not delete or modify any other messages.
- **Google Sheets:** a single spreadsheet owned by the developer, which the app reads (to avoid duplicate entries) and writes (to add the extracted purchase details).

The app does not access any other Google data.

## How the data is used

The data is used for one purpose only: extracting purchase information from receipts and writing it to the developer's own spreadsheet, in order to track personal spending. Verification codes are read only to complete the developer's own sign-in to retailer accounts, and are not stored.

## Storage, processing and security

- Receipt data is stored only in the developer's own Google Sheet.
- Receipt attachments that need text recognition are processed by an OCR server that the developer runs on their own local network. Their content is not sent to any third-party service.
- The app runs on a device in the developer's own home. An OAuth token file, retailer login credentials, and retailer session cookies are kept in local configuration files on that device, with restricted file permissions. They are not committed to source control, shared, or uploaded anywhere.
- No data is stored on any external server or service operated by the developer.

## Sharing

The app does not sell, share, or transfer Google user data to any third party, and it does not use that data for advertising or for training machine learning models.

## Google API Services User Data Policy

AutoGrocery's use and transfer of information received from Google APIs to any other app will adhere to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the Limited Use requirements.

## Retention and revoking access

Data remains in the developer's own spreadsheet until the developer deletes it. Access can be revoked at any time from the Google Account permissions page ([myaccount.google.com/permissions](https://myaccount.google.com/permissions)), and the local token file can be deleted from the device.

## Changes to this policy

If this policy changes, the updated version will be posted on this page with a new "last updated" date.

## Contact

Questions about this policy: **u4an7guf3@mozmail.com**