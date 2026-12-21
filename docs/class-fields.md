# Locked class fields and admin mode

Lock a field when a controller or integration owns its value. Studio displays the field as read-only and the server rejects attempts to change it through the Studio API.

## Lock a field

Select the field in the class editor and enable **Locked**. In a JSON class definition, set `locked` to `true`.

```json
{ "name": "sku", "type": "input", "locked": true }
```

Fields of type `newsletterconfirmed` always remain locked in normal editing.

## How writes work

| Write path | Behavior |
|---|---|
| Studio save, patch, create, grid or CSV import | A new field must be empty. An update can omit the field or repeat its stored value. |
| Studio in admin mode | A user with `objects.admin_mode` can edit locked fields. |
| Controllers and services outside the Studio write path | Application code can set the field. |

Restoring an older version and applying inheritance overrides follow separate paths. A field lock does not replace object access checks.

## Edit a locked field

1. Grant `objects.admin_mode` to the appropriate role.
2. Open the object and enable **Admin mode** in the **More** menu. Check that the indicator appears before editing.
3. Save the changes and exit admin mode from the same menu.

The browser keeps the mode in memory until reload and sends `X-Tonkago-Admin-Mode: 1`. The server checks the permission on each request.
