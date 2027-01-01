"""Two fixed local agents. Input is data, never a program or destination."""
import json
import os
import sys
import time

if any(k.startswith("KERYNEX_") for k in os.environ):
    sys.exit(2)
role, mode = sys.argv[1:]
data = json.load(sys.stdin)
if mode == "delay":
    time.sleep(3)
if role == "outline" and set(data) == {"text"}:
    print(json.dumps({"words": len(data["text"].split()), "next": "other" if mode == "expand" else "review"}))
elif role == "review" and set(data) == {"words"}:
    print(json.dumps({"next": "outline"} if mode == "cycle" else {"accepted": data["words"] > 0}))
else:
    sys.exit(1)
