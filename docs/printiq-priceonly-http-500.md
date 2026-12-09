# printIQ GetPrice HTTP 500 with a catalogue product

The ADS Australia printIQ site returned HTTP 500 when pricing one unit of a configured catalogue product. One unit matches the quantity on reference quote Q52033. printIQ support confirmed that the GetPrice endpoint accepts ProductCode with PriceOnly enabled and discards the calculated quote. The cause of this HTTP 500 is still unknown.

## Request

POST https://adsaust.printiq.com/api/QuoteProcess/GetPrice?LoginToken={token}

Content-Type: application/json

Save the exact request body below as request.json to repeat the test.

```json
{"CustomerCode":"C00429","ProductCode":"FL 0.38mm PVC SS 662.5 x 585","PriceOnly":true,"SkipFreight":true,"SelectedQuantity":{"Quantity":1,"Kinds":1}}
```

Use a fresh printIQ application login token in the query string. Set the PowerShell variable $getPriceUrl to the endpoint URL with that query parameter, then run:

```powershell
curl.exe --silent --show-error --header 'Content-Type: application/json' --data-binary '@request.json' --write-out '\nHTTP %{http_code}\n' $getPriceUrl
```

## Observed results

| Client | Request timestamp (AEDT, UTC+11) | Result |
| --- | --- | --- |
| PowerShell Invoke-WebRequest | 2026-12-09 22:26:37.730 +11:00 | HTTP 500 |
| curl 8.23.0 | 2026-12-09 22:28:59.057 +11:00 | HTTP 500 |

Both responses contained:

```json
{"Message":"An error has occurred."}
```

PowerShell obtained the login token for both recorded pricing requests. Three earlier GetPrice attempts were also reported to return HTTP 500, including a one-unit attempt. The earlier attempts have no verified request capture or timestamp in this report.

The timestamps above can be used to look up the requests in the printIQ server logs.
