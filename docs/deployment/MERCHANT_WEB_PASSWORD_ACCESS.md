# Merchant Web password access

This feature links a Merchant Web credential to an existing merchant user. The user's active store memberships determine their access. An owner or staff member uses the same username across their authorized stores.

Use [Merchant Web](https://merchant.abashyaka.com/) for staging sign-in. The existing Cloudflare Tunnel routes the merchant hostname to `http://nginx:80`. The [staging fallback](https://api.abashyaka.com/merchant/) remains available.

## Issue a credential

1. Open **Admin → Merchant Registry → View details → Merchant Web Access** for an approved merchant.
2. Select the owner or staff member and choose **Issue credentials**. The owner's username uses the store name and merchant ID, for example `hotel-chandan-am-1001`. Staff usernames include a member suffix. Share the displayed username and 12-character temporary password privately. The temporary password expires after 24 hours.
3. The member signs in to Merchant Web and chooses their own password of at least eight characters. The first sign-in grants workspace access after the temporary password has been replaced.
4. Use **Reset password** for a replacement temporary password or **Revoke access** to disable web sign-in. These actions apply to the member across their stores. The audit records identify the administrator, member, and store from which the action was initiated.

An account with the older generated username can use it until an Admin resets the password. Resetting that account issues the new username format. Later resets keep the new username stable.

Merchant Web tokens carry a dedicated audience and credential version. Refresh preserves that scope. Reset and revocation invalidate active web sessions through the credential version. Existing Android authentication uses the established session path.

## Store operations

- **Store Profile** shows the selected store. The owner can update its name, description, street address, phone, and storefront photo.
- **Stores & Claims** supports adding a branch, finding an existing listing, requesting ownership, and viewing claim status. Admin reviews the request. First-time web credentials are issued to existing approved merchant members.
- **Catalog & Inventory** supports product and service management, custom categories, publishing, stock tracking, product images, MRP, GST configuration, food dietary labels, and grocery pack prices and quantities. The product editor displays the internal product code.
- **Hours & Coverage** includes the appointment calendar and date-specific hours and closures. Authorized users can add, edit, close, or reopen unbooked future slots.
- **Platform Orders** includes printable order tickets and rider handover controls. **Service Requests** supports rescheduling an accepted appointment to an eligible replacement slot and notifying the customer.
- **Offers**, **Team & Staff**, **Store Analytics**, and read-only **Payables & settlements** use the existing merchant APIs.

## Staging rollout

Apply the additive migration `056_merchant_web_credentials.sql` to the isolated QA database before testing against the password login route. Validate credential issuance and first sign-in with synthetic merchant identities and two separate stores, then check access after reset and revocation. Verify the browser can refresh a web session and the merchant's existing Android session stays usable.

Shared staging has migration 056, the credential API, and both web builds. The rollout retained a pre-migration database backup and the prior API, Admin, and gateway configurations. Leave the new table and session column in place for an application rollback. The public route and sign-in page passed smoke checks. Authenticated pilot checks still need a provisioned merchant account.
