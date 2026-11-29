# Type C Excel processing

Apply `045_type_c_excel.sql` and `046_type_c_campaigns.sql` before running the updated API. Existing tenant types
and the default Type A are unchanged. A super admin can select Type C when creating
a tenant; tenant types remain immutable through the update API.

## Using the workspace

1. Create/select a Type C tenant.
2. Open Settings to configure stock-and-finish names, rates per square metre and
   DS loading percentages. Only super admins can manage these rates.
3. On the campaign dashboard, choose Create Campaign and upload an `.xlsx` workbook
   with `PRINT DB` and `DL ANZ ALLOCATION` sheets.
4. Enter a campaign name, then validate/preview or save directly. Missing rates
   are listed with a shortcut to Settings. Unmatched items default to SS without
   a matching-warning panel.
5. Save Campaign. It appears in the dashboard and can be reopened after refresh.
6. Generate and download `ADS-<original filename>.xlsx` from the saved campaign
   or its dashboard row. Configure missing pricing and save again for draft campaigns.

Type C uses the Type A application shell and the same light/dark theme toggle.
The supplied Fusion artwork appears in the dashboard banner and editor, with
CSS blending for each theme. Saved source workbooks, calculation previews and
applied pricing snapshots are stored in tenant-scoped PostgreSQL records.
Generated files are produced in memory. Switching tenants unmounts the workspace
and aborts its requests. Saved exports use the campaign's pricing snapshot;
validate and save again to apply current stock settings. Revision checks prevent
stale edits from overwriting a newer campaign or downloading a newer revision
than the one selected. Source workbooks and pricing snapshots are never returned
in campaign JSON responses.

## Workbook rules

Items start at column AC in the allocation sheet:

- Row 4: artwork name; match PRINT DB column C.
- Row 5: width x height in millimetres; match PRINT DB column E.
- Row 6: stock and finish; match this tenant's stock pricing.
- Row 7: quantity, read directly. Formulas require a saved numeric result in the
  uploaded workbook; recalculate and save in Excel before uploading changed data.
- PRINT DB column F: DS/SS. Blank or zero is SS. An item with no PRINT DB match
  receives SS. Conflicting matches are rejected.
  A validated direct row-4 formula reference takes precedence over text matching.

Matching ignores case and repeated whitespace while retaining punctuation and
stock/finish distinctions. Decimal dimensions and `x`/`X`/`×` separators are accepted.
Dimension matching compares width and height, not just their product.

Four rows are appended after the allocation data (155–158 in the supplied sample):

| Row | Calculation |
| --- | --- |
| DS/SS | Matched value, default SS |
| Clean Qty | Row 7 quantity, with no NZ exclusion or pack/set multiplication |
| SQM | Width × height × Clean Qty / 1,000,000 |
| Price | SQM × stock rate; multiply by (1 + loading percent / 100) only for DS |

Results are numeric snapshots; upload and generate again after source quantities
or pricing change. SQM and price display two decimal places while retaining their
underlying precision. Re-uploading a generated workbook replaces its four result
rows rather than appending duplicate rows. Missing rates for positive quantities
block generation. Zero-quantity items have zero price without requiring a rate.

Unchanged workbook parts are preserved. The exporter updates the allocation sheet,
adds a numeric display style, removes an obsolete calculation chain, and manages
the generated rates sheet. It does not repair existing source formula errors
(the supplied PRINT DB includes pre-existing `#REF!` formulas).

Super admins receive a `STOCK RATES` sheet with stock, rate, DS loading percentage,
total SQM, total price and the UTC generation timestamp. Other roles receive no
STOCK RATES sheet, including on re-upload of a privileged export. Unused shared
strings and stock-related defined names are removed/redacted to avoid residual
rate-sheet text. Calculated prices do not reference the removed sheet.

## Isolation and limits

All `/api/type-c/*` routes authenticate the user and check the effective tenant is
Type C. Non-super-admin tenant selection derives from the authenticated user;
super admins must explicitly select a tenant. Rate queries and mutations always
include `tenant_id`. Regular users can preview/export but cannot access pricing
settings. Type A campaigns and Type B orders retain their existing implementations.

Uploads are limited to 20 MB compressed, 100 MB expanded and 5,000 ZIP members.
Only `.xlsx` is supported. Processing does not execute workbook macros or fetch
external workbook links. Formula cells read by the processor must have saved
results in the uploaded workbook.

## Verification

- `go -C apps/api test ./...`
- Set `FLOWIQ_TEST_DATABASE_URL` for disposable-schema isolation and migration tests.
- Set `FLOWIQ_TYPE_C_SAMPLE` to a local copy of the sample input for real-template
  checks. Optional `FLOWIQ_TYPE_C_OUTPUT_DIR` saves test exports for inspection.
- `npm run build --workspace @flowiq/web`

Tests cover DS-only loading, default SS, decimal dimensions, source preservation,
replacement on reprocessing, missing rates, invalid input, tenant separation,
role-based sheet omission, and rejection of Type A/B access to Type C routes.
