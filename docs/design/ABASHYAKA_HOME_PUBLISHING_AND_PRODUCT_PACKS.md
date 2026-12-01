# Home publishing and Grocery pack sizes

## Admin Home publishing

Open **App UI Control** in the Admin Portal. The Home editor controls the category shortcuts and the order, visibility and card limits of the supported Home sections. The app renders these sections with its existing Light and Dark themes and uses the current catalogs, listings and offers as data sources.

1. Add a Home slide and upload a JPEG, PNG or WebP image smaller than 10 MB. Enter a description for screen readers.
2. Select Compact (3:1) or Standard (2:1), choose how the image fits, and set its position. Choose swipe-only playback or a slide duration between 4 and 30 seconds.
3. Set the start and end in IST. Select the eligible service areas, or leave the selection empty for all areas. Set the destination and mark paid placements as Sponsored.
4. Preview the draft by service area, time, device width and appearance. Use **Save draft** for review and **Publish Home** when it is ready. Edit and publish the paused state to take a slide out of rotation. **Restore previous** brings back the last published Home version.

The public Home endpoint returns the published version and currently eligible slides. Customers receive updates on refresh, and open sessions with a published Home configuration check for updates every two minutes. Slide images use MinIO through the existing API.

## Merchant and Admin product catalog

For a Grocery product, use **Add pack size** in the Merchant Android catalog or in **Merchant Registry → Product Catalog** on Admin Web. Each pack has a size label, selling price, optional regular price and its own stock status or tracked quantity.

Grocery lists the product once. The customer chooses a pack in product details and then chooses the number of packs. The discounted price and subtotal reflect the selected pack. The cart, checkout and merchant order use the exact pack ID. Checkout rechecks price and stock. Product records with a single selling unit retain their existing quick-add path.

## Customer Food browsing

**Home → Food** and **Explore → Categories → Food** open the same shopping screen for the customer's selected locality. **Home → More** opens the Categories view of Explore. The Food list reads published dishes from approved local merchants in pages of 24, with the merchant name and price beside each dish. Customers can add directly or open dish details to choose a quantity. **View cart** leads to the existing order review. Moving to a different merchant requires the customer to confirm replacing the current cart.

Deploy the API with `GET /api/v1/food/products` before distributing an APK with the new Food screen. The endpoint uses the existing merchant catalog and service-area settings, with no new database migration.

## Local retail pickup

Shops, Electronics, Fashion, and Home & Furniture open the local product list from Home and Explore. The list uses approved merchants and published products in the selected locality. Customers can add priced, available items to the existing single-merchant cart and review a shop pickup order. The API checks merchant hours, pricing and inventory at checkout. The merchant sees a shop order with customer pickup in Orders & Fulfillment.

The Android release requires `GET /api/v1/retail/products`, pickup capability in cart validation, and locality filtering on discovery endpoints. This release uses the existing checkout, order and payment records. Deploy the API before installing the Android update for live acceptance.

## Internal product codes

Merchant Android and the Admin Portal show the assigned product code beside the listing and in the product editor. The code uses the merchant ID and the next number for that merchant, for example `AM-1001-1`. Grocery pack sizes share their parent listing's code.

Migration `055_merchant_product_codes.sql` assigns codes to existing listings and initializes each merchant's counter. Edits preserve the code. Removing a product archives the listing and its code for historical reference. Customer catalog responses exclude the code.

## Release dependency

Apply migrations `052_app_home_configuration.sql` and `053_merchant_product_packs.sql` to the approved target before deploying the matching API and Admin Portal. The APK keeps its default Home layout and the existing catalog behavior on an older API. Existing orders and single-unit products have no data conversion requirement.
