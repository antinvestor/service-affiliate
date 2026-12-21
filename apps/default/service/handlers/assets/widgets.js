/* Drop-in widgets. No build step.
   <script src="https://api.stawi.org/affiliate/sdk/widgets.js"></script>
   <stawi-affiliate-share code="k7Qx" destination="https://stawicv.com" accent="#146356"></stawi-affiliate-share>
   <stawi-affiliate-join program="stawicv" accent="#146356"></stawi-affiliate-join>
   <stawi-affiliate-dashboard token="..." program="stawicv" accent="#146356"></stawi-affiliate-dashboard>
*/
(function () {
  var script = document.currentScript;
  var endpoint = (script && script.getAttribute("data-endpoint")) || "https://api.stawi.org";

  function accentOf(el) {
    return el.getAttribute("accent") || el.getAttribute("data-accent") || "#146356";
  }

  class Share extends HTMLElement {
    connectedCallback() {
      var code = this.getAttribute("code") || "";
      var dest = this.getAttribute("destination") || "";
      var url = endpoint + "/affiliate/go/" + encodeURIComponent(code);
      var accent = accentOf(this);
      this.innerHTML =
        '<div style="font:14px/1.4 system-ui,sans-serif;display:flex;gap:8px;align-items:center;flex-wrap:wrap">' +
        '<input readonly value="' + url + '" style="flex:1;min-width:180px;padding:8px;border:1px solid #ddd;border-radius:8px">' +
        '<button type="button" data-act="copy" style="background:' + accent + ';color:#fff;border:0;border-radius:8px;padding:8px 12px">Copy</button>' +
        '<a data-act="share" style="color:' + accent + '">Share</a>' +
        '<img alt="QR" width="72" height="72" src="https://api.qrserver.com/v1/create-qr-code/?size=72x72&data=' + encodeURIComponent(url) + '">' +
        "</div>";
      var input = this.querySelector("input");
      this.querySelector("[data-act=copy]").onclick = function () {
        if (navigator.clipboard) navigator.clipboard.writeText(input.value);
      };
      this.querySelector("[data-act=share]").onclick = function () {
        var shareUrl = dest ? dest + (dest.indexOf("?") >= 0 ? "&" : "?") + "ref=" + encodeURIComponent(code) : url;
        if (navigator.share) navigator.share({ url: shareUrl });
        else window.open("https://twitter.com/intent/tweet?url=" + encodeURIComponent(shareUrl), "_blank");
      };
    }
  }

  class Join extends HTMLElement {
    connectedCallback() {
      var program = this.getAttribute("program") || "";
      var accent = accentOf(this);
      this.innerHTML =
        '<form style="font:14px system-ui,sans-serif;display:grid;gap:8px;max-width:360px">' +
        '<label>Display name <input name="handle" required style="width:100%;padding:8px"></label>' +
        '<label>Kind <select name="kind"><option value="individual">Individual</option><option value="business">Business</option></select></label>' +
        '<button style="background:' + accent + ';color:#fff;border:0;border-radius:8px;padding:8px">Join the program</button>' +
        '<p data-out style="margin:0"></p></form>';
      var form = this.querySelector("form");
      var out = this.querySelector("[data-out]");
      var token = this.getAttribute("token") || "";
      form.onsubmit = function (ev) {
        ev.preventDefault();
        var body = { programKey: program, kind: form.kind.value, displayHandle: form.handle.value };
        fetch(endpoint + "/affiliate/affiliate.v1.AffiliateService/Enroll", {
          method: "POST",
          headers: { "Content-Type": "application/json", Authorization: token ? "Bearer " + token : "" },
          body: JSON.stringify(body)
        }).then(function (r) { return r.json(); }).then(function (res) {
          out.textContent = res.code ? "Your code is " + res.code : (res.message || "Request sent");
        }).catch(function () { out.textContent = "Could not join"; });
      };
    }
  }

  class Dashboard extends HTMLElement {
    connectedCallback() {
      var accent = accentOf(this);
      var src = endpoint + "/affiliate/embed/dashboard.html";
      this.innerHTML = '<iframe title="Affiliate earnings" style="width:100%;min-height:520px;border:1px solid ' + accent + ';border-radius:12px"></iframe>';
      var frame = this.querySelector("iframe");
      frame.src = src;
      var token = this.getAttribute("token") || "";
      var program = this.getAttribute("program") || "";
      frame.addEventListener("load", function () {
        frame.contentWindow.postMessage({ stawiAff: true, token: token, program: program, accent: accent }, endpoint);
      });
    }
  }

  customElements.define("stawi-affiliate-share", Share);
  customElements.define("stawi-affiliate-join", Join);
  customElements.define("stawi-affiliate-dashboard", Dashboard);
})();
