package gragas.p

import rego.v1

deny contains "x" if http.send({"method": "get", "url": "http://127.0.0.1:1"})
