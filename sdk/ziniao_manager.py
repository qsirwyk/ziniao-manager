"""Client for the local Ziniao Manager. Requires requests and playwright."""
import os
from contextlib import contextmanager
from urllib.parse import quote

import requests
from playwright.sync_api import sync_playwright


class ZiniaoManager:
    def __init__(self, token=None):
        self.http = requests.Session()
        self.http.trust_env = False
        self.http.headers["Authorization"] = "Bearer " + (token or os.environ["ZINIAO_TOKEN"])

    def call(self, path, method="GET"):
        response = self.http.request(method, "http://127.0.0.1:16852" + path,
                                     allow_redirects=False, timeout=300)
        if response.status_code == 409:
            raise RuntimeError(response.json()["error"])
        response.raise_for_status()
        return response.json()

    def shops(self):
        return self.call("/shops")

    @contextmanager
    def connect(self, shop_id, *, open_if_needed=True):
        path = "/shops/" + quote(str(shop_id), safe="")
        row = self.call(path + "/open", "POST") if open_if_needed else self.call(path + "/cdp")
        with sync_playwright() as p:
            browser = p.chromium.connect_over_cdp(f"http://127.0.0.1:{row['debuggingPort']}")
            yield browser.contexts[0]

