/* Stawi affiliate capture. One script tag, no build step.
   <script src="https://api.stawi.org/affiliate/sdk/aff.js" data-program="stawicv" data-partition="" async></script>
*/
(function () {
  var script = document.currentScript || document.querySelector("script[data-program]");
  var program = (script && script.getAttribute("data-program")) || "";
  var partition = (script && script.getAttribute("data-partition")) || "";
  var endpoint = (script && script.getAttribute("data-endpoint")) || "https://api.stawi.org";
  var COOKIE = "stawi_aff";
  var DAYS = 30;

  function param(name) {
    return new URLSearchParams(location.search).get(name) || "";
  }
  function writeCookie(id) {
    var exp = new Date(Date.now() + DAYS * 864e5).toUTCString();
    document.cookie = COOKIE + "=" + encodeURIComponent(id) + "; Path=/; Expires=" + exp + "; SameSite=Lax";
    try { localStorage.setItem(COOKIE, id); } catch (e) {}
  }
  function readCookie() {
    var m = document.cookie.match(new RegExp("(?:^|; )" + COOKIE + "=([^;]*)"));
    if (m) return decodeURIComponent(m[1]);
    try { return localStorage.getItem(COOKIE) || ""; } catch (e) { return ""; }
  }
  function strip(names) {
    var url = new URL(location.href);
    names.forEach(function (n) { url.searchParams.delete(n); });
    history.replaceState({}, "", url.pathname + url.search + url.hash);
  }
  function beacon(id) {
    fetch(endpoint + "/affiliate/beacon", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ click_id: id }),
      keepalive: true,
      credentials: "omit"
    }).catch(function () {});
  }
  function remember(id) {
    if (!id) return;
    writeCookie(id);
    beacon(id);
  }
  var click = param("aff_click");
  var ref = param("ref");
  if (click) {
    remember(click);
    strip(["aff_click"]);
  } else if (ref && program) {
    fetch(endpoint + "/affiliate/touch", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ program: program, code: ref, partition: partition, landing: location.href, referrer: document.referrer }),
      credentials: "omit"
    }).then(function (r) { return r.json(); }).then(function (body) {
      remember(body.click_id);
      strip(["ref"]);
    }).catch(function () {});
  } else {
    var existing = readCookie();
    if (existing) beacon(existing);
  }
  window.stawiAff = {
    clickId: function () { return readCookie(); },
    attach: function (profileToken) {
      window.dispatchEvent(new CustomEvent("stawi-aff-attach", { detail: { clickId: readCookie(), profileToken: profileToken } }));
    }
  };
})();
