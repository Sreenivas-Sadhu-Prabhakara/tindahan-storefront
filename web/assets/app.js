/* Tindahan Storefront — the local interface.
 *
 * Every price, every total and every rule about what can be ordered lives in
 * the Go package behind /api. This file reads the answers and draws them; it
 * never adds money together or rounds a line itself, so there is no second copy
 * of the arithmetic to drift out of step with the one that is tested. The order
 * total a customer reads is the one /api/quote worked out.
 *
 * Everything is built with createElement and textContent, never innerHTML, so a
 * product name or a note the owner typed goes into the page as text and never
 * as markup, and the strict content policy in the document head stays strict. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  /* ---------- state the page keeps ---------- */

  var state = null;       // last /api/state
  var cart = {};          // productId -> quantity the shopper typed (a string)
  var fulfilment = "";    // "pickup" or "delivery"
  var quoteTimer = null;

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + b.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) {
    b.addEventListener("click", function () { show(b.getAttribute("data-tab")); });
  });

  /* ---------- storefront ---------- */

  function configured() {
    return state && state.shop && state.shop.name && state.whatsAppTo;
  }

  function drawHead() {
    var host = byId("sf-head");
    clear(host);
    var name = (state.shop.name || "").trim();
    host.appendChild(el("h2", null, name || "Your storefront"));
    if (state.shop.note) host.appendChild(el("p", "shop-note", state.shop.note));
    byId("sf-setup").hidden = configured();
  }

  function drawFulfilment() {
    var host = byId("sf-fulfilment-options");
    clear(host);
    var opts = [];
    if (state.shop.offersPickup) opts.push(["pickup", "Pickup", state.shop.pickupNote]);
    if (state.shop.offersDelivery) opts.push(["delivery", "Home delivery", state.shop.deliveryNote]);

    if (!opts.length) {
      host.appendChild(el("p", "empty", "The shop has not set pickup or delivery yet."));
      byId("sf-fulfilment").hidden = false;
      fulfilment = "";
      byId("c-address-field").hidden = true;
      return;
    }
    byId("sf-fulfilment").hidden = false;
    if (!fulfilment || !opts.some(function (o) { return o[0] === fulfilment; })) {
      fulfilment = opts[0][0];
    }
    opts.forEach(function (o) {
      var wrap = el("label", "radio");
      var input = document.createElement("input");
      input.type = "radio";
      input.name = "fulfilment";
      input.value = o[0];
      input.checked = o[0] === fulfilment;
      input.addEventListener("change", function () {
        fulfilment = o[0];
        byId("c-address-field").hidden = fulfilment !== "delivery";
        requote();
      });
      wrap.appendChild(input);
      var txt = el("span");
      txt.appendChild(el("strong", null, o[1]));
      if (o[0] === "delivery" && Number(state.shop.deliveryFee) > 0) {
        txt.appendChild(el("span", "radio-sub", "fee " + feeDisplay()));
      }
      if (o[2]) txt.appendChild(el("span", "radio-sub", o[2]));
      wrap.appendChild(txt);
      host.appendChild(wrap);
    });
    byId("c-address-field").hidden = fulfilment !== "delivery";
  }

  // feeDisplay reads the fee from state; it is only ever shown, never summed.
  function feeDisplay() {
    return state.deliveryFeePlain ? state.currency.symbol + state.deliveryFeePlain : "";
  }

  function stepper(product) {
    var row = el("div", "stepper");
    var sub = document.createElement("button");
    sub.type = "button";
    sub.className = "step";
    sub.textContent = "−";
    sub.setAttribute("aria-label", "Remove one " + product.name);
    var input = document.createElement("input");
    input.type = "text";
    input.inputMode = "decimal";
    input.className = "qty";
    input.value = cart[product.id] || "";
    input.setAttribute("aria-label", "Quantity of " + product.name);
    input.placeholder = "0";
    var add = document.createElement("button");
    add.type = "button";
    add.className = "step";
    add.textContent = "+";
    add.setAttribute("aria-label", "Add one " + product.name);

    function set(v) {
      if (v <= 0) { input.value = ""; delete cart[product.id]; }
      else { input.value = String(v); cart[product.id] = String(v); }
      card.classList.toggle("in-cart", !!cart[product.id]);
      requote();
    }
    function cur() { var n = parseFloat(input.value); return isNaN(n) ? 0 : n; }
    sub.addEventListener("click", function () { set(Math.max(0, Math.round((cur() - 1) * 1000) / 1000)); });
    add.addEventListener("click", function () { set(Math.round((cur() + 1) * 1000) / 1000); });
    input.addEventListener("input", function () {
      var v = input.value.trim();
      if (v === "") { delete cart[product.id]; } else { cart[product.id] = v; }
      card.classList.toggle("in-cart", !!cart[product.id]);
      requote();
    });
    row.appendChild(sub); row.appendChild(input); row.appendChild(add);
    var card; // assigned by caller before use
    row.bindCard = function (c) { card = c; };
    return row;
  }

  function productCard(product, cur) {
    var card = el("div", "prod");
    if (cart[product.id]) card.classList.add("in-cart");
    var info = el("div", "prod-info");
    info.appendChild(el("span", "prod-name", product.name));
    var meta = el("span", "prod-meta");
    meta.appendChild(el("span", "price", product.priceDisplay));
    if (product.unit) meta.appendChild(el("span", "unit", product.unit));
    info.appendChild(meta);
    if (product.note) info.appendChild(el("span", "prod-note", product.note));
    card.appendChild(info);
    var st = stepper(product);
    st.bindCard(card);
    card.appendChild(st);
    return card;
  }

  function drawProducts() {
    var host = byId("sf-products");
    clear(host);
    var available = state.products.filter(function (p) { return p.available; });
    byId("sf-products-empty").hidden = available.length > 0;
    if (!available.length) return;

    // group by category, keeping the server's order
    var groups = {}, order = [];
    available.forEach(function (p) {
      var key = p.category || "";
      if (!(key in groups)) { groups[key] = []; order.push(key); }
      groups[key].push(p);
    });
    order.forEach(function (key) {
      if (key) host.appendChild(el("h4", "cat-head", key));
      var list = el("div", "prod-list");
      groups[key].forEach(function (p) { list.appendChild(productCard(p, state.currency)); });
      host.appendChild(list);
    });
  }

  function requote() {
    if (quoteTimer) clearTimeout(quoteTimer);
    quoteTimer = setTimeout(runQuote, 180);
  }

  // basketLines sends what the shopper typed, so bad input like "1,5" is caught
  // and explained by the server. A clean zero ("0", "0.00") means "none", not a
  // mistake, so it is simply not sent rather than reported as an error.
  var cleanZero = /^0*(\.0*)?$/;
  function basketLines() {
    return Object.keys(cart)
      .filter(function (id) { var v = String(cart[id]).trim(); return v !== "" && !cleanZero.test(v); })
      .map(function (id) { return { productId: id, qty: cart[id] }; });
  }

  function hasPositive() {
    return Object.keys(cart).some(function (id) {
      var n = parseFloat(cart[id]); return !isNaN(n) && n > 0;
    });
  }

  function runQuote() {
    var summary = byId("sf-summary");
    if (!hasPositive()) {
      clear(summary);
      summary.appendChild(el("p", "empty", "Add items above to start your order."));
      drawSend(null);
      return;
    }
    api("POST", "api/quote", {
      lines: basketLines(),
      fulfilment: fulfilment,
      customer: {
        name: byId("c-name").value,
        phone: byId("c-phone").value,
        address: byId("c-address").value,
        note: byId("c-note").value
      }
    }).then(drawQuote).catch(fail);
  }

  function drawQuote(q) {
    var host = byId("sf-summary");
    clear(host);

    if (q.lines && q.lines.length) {
      var table = el("table", "breakdown");
      var tb = el("tbody");
      var anyRounded = false;
      q.lines.forEach(function (l) {
        var tr = el("tr");
        var name = el("td");
        name.appendChild(el("span", "ln-name", l.name));
        var sub = l.qtyDisplay + (l.unit ? " " + l.unit : "") + " × " + l.unitPriceDisplay;
        name.appendChild(el("span", "ln-sub", sub));
        tr.appendChild(name);
        var amt = el("td", "num", l.lineTotalDisplay + (l.rounded ? " *" : ""));
        tr.appendChild(amt);
        tb.appendChild(tr);
        if (l.rounded) anyRounded = true;
      });
      var subtotal = el("tr", "sub");
      subtotal.appendChild(el("td", null, "Items"));
      subtotal.appendChild(el("td", "num", q.subtotalDisplay));
      tb.appendChild(subtotal);
      if (q.fulfilment === "delivery") {
        var dl = el("tr", "sub");
        dl.appendChild(el("td", null, "Delivery"));
        dl.appendChild(el("td", "num", q.deliveryFeeDisplay));
        tb.appendChild(dl);
      }
      var total = el("tr", "total");
      total.appendChild(el("td", null, "Total (" + q.currency.code + ")"));
      total.appendChild(el("td", "num", q.totalDisplay));
      tb.appendChild(total);
      table.appendChild(tb);
      host.appendChild(table);
      if (anyRounded) host.appendChild(el("p", "rounded-note", "* rounded to the nearest " + q.currency.symbol + "0.01."));
    }

    if (q.problems && q.problems.length) {
      var box = el("div", "problems");
      box.appendChild(el("strong", null, q.problems.length === 1 ? "One thing to fix:" : "A few things to fix:"));
      var ul = el("ul");
      q.problems.forEach(function (p) { ul.appendChild(el("li", null, p)); });
      box.appendChild(ul);
      host.appendChild(box);
    }
    drawSend(q);
  }

  function drawSend(q) {
    var host = byId("sf-send");
    clear(host);
    var note = byId("sf-send-note");
    if (!q) { note.textContent = ""; return; }

    if (q.ok && q.whatsAppLink) {
      var a = el("a", "btn primary send", "Open WhatsApp to send this order");
      a.href = q.whatsAppLink;
      a.target = "_blank";
      a.rel = "noopener";
      a.addEventListener("click", function () {
        note.textContent = "We opened WhatsApp with your order written out. Press send there to place it — this page cannot send it for you. The shop will reply to confirm.";
      });
      host.appendChild(a);
      note.textContent = "This prepares the order and opens WhatsApp. You send it yourself; nothing has been sent or placed yet.";
    } else {
      var b = el("button", "btn primary send", "Open WhatsApp to send this order");
      b.type = "button";
      b.disabled = true;
      host.appendChild(b);
      note.textContent = "Fix the points above and the button turns on. Nothing has been sent.";
    }
  }

  function drawStorefront() {
    drawHead();
    drawFulfilment();
    drawProducts();
    runQuote();
  }

  ["c-name", "c-phone", "c-address", "c-note"].forEach(function (id) {
    byId(id).addEventListener("input", requote);
  });

  /* ---------- catalog (owner) ---------- */

  function priceUnitHint() {
    byId("p-price-unit").textContent = state ? "in " + state.currency.symbol + " (" + state.currency.code + ")" : "";
  }

  function drawCatWarn() {
    var host = byId("cat-warn");
    clear(host);
    if (!state.lookAlikes || !state.lookAlikes.length) return;
    state.lookAlikes.forEach(function (names) {
      host.appendChild(el("div", "warnbox",
        "Two items read almost the same to a customer: " + names.join(" / ") +
        ". Rename or remove one so a shopper is not shown the same thing twice."));
    });
  }

  function drawCatList() {
    var host = byId("cat-list");
    clear(host);
    byId("cat-empty").hidden = state.products.length > 0;

    state.products.forEach(function (p) {
      var card = el("div", "cat-row" + (p.available ? "" : " off"));
      var main = el("div", "cat-main");
      main.appendChild(el("span", "cat-name", p.name));
      var meta = el("span", "cat-meta");
      meta.appendChild(el("span", "price", p.priceDisplay));
      if (p.unit) meta.appendChild(el("span", "unit", p.unit));
      if (p.category) meta.appendChild(el("span", "tagpill", p.category));
      meta.appendChild(el("span", p.available ? "stat on" : "stat off", p.available ? "on sale" : "off"));
      main.appendChild(meta);
      if (p.note) main.appendChild(el("span", "cat-note", p.note));
      card.appendChild(main);

      var acts = el("div", "cat-acts");
      var toggle = el("button", "mini", p.available ? "Mark sold out" : "Put on sale");
      toggle.type = "button";
      toggle.addEventListener("click", function () { saveProduct(Object.assign({}, p, { available: !p.available, price: p.pricePlain })); });
      acts.appendChild(toggle);
      var edit = el("button", "mini", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadProduct(p); });
      acts.appendChild(edit);
      var rm = el("button", "mini danger", "Remove");
      rm.type = "button";
      rm.addEventListener("click", function () { removeProduct(p); });
      acts.appendChild(rm);
      card.appendChild(acts);
      host.appendChild(card);
    });
  }

  function loadProduct(p) {
    byId("p-id").value = p.id;
    byId("p-name").value = p.name;
    byId("p-unit").value = p.unit || "";
    byId("p-price").value = p.pricePlain;
    byId("p-category").value = p.category || "";
    byId("p-note").value = p.note || "";
    byId("p-available").checked = !!p.available;
    show("catalog");
    window.scrollTo(0, 0);
    flash("Editing " + p.name + ". Save to update it.", "ok");
  }

  function saveProduct(payload) {
    return api("PUT", "api/product", payload)
      .then(function () { return refresh(); })
      .catch(fail);
  }

  function removeProduct(p) {
    api("DELETE", "api/product?id=" + encodeURIComponent(p.id))
      .then(function () { flash("Removed " + p.name + ".", "ok"); return refresh(); })
      .catch(fail);
  }

  byId("prod-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/product", {
      id: byId("p-id").value,
      name: byId("p-name").value,
      unit: byId("p-unit").value,
      price: byId("p-price").value,
      category: byId("p-category").value,
      note: byId("p-note").value,
      available: byId("p-available").checked
    }).then(function (saved) {
      byId("prod-form").reset();
      byId("p-id").value = "";
      byId("p-available").checked = true;
      flash("Saved " + saved.name + ".", "ok");
      return refresh();
    }).catch(fail);
  });
  byId("prod-clear").addEventListener("click", function () {
    window.setTimeout(function () { byId("p-id").value = ""; byId("p-available").checked = true; flash(""); }, 0);
  });

  /* ---------- settings (owner) ---------- */

  function drawSettings() {
    var s = state.shop;
    byId("s-name").value = s.name || "";
    byId("s-whatsapp").value = s.whatsApp || "";
    byId("s-note").value = s.note || "";
    byId("s-pickup").checked = !!s.offersPickup;
    byId("s-delivery").checked = !!s.offersDelivery;
    byId("s-fee").value = state.deliveryFeePlain || "0.00";
    byId("s-min").value = state.minimumOrderPlain || "0.00";
    byId("s-pickup-note").value = s.pickupNote || "";
    byId("s-delivery-note").value = s.deliveryNote || "";

    var sel = byId("s-currency");
    clear(sel);
    state.currencies.forEach(function (c) {
      var o = document.createElement("option");
      o.value = c.code;
      o.textContent = c.code + "  " + c.symbol;
      sel.appendChild(o);
    });
    sel.value = state.currency.code;

    var note = byId("s-whatsapp-note");
    note.textContent = "";
    note.removeAttribute("data-level");
    if (state.whatsAppError) {
      note.textContent = state.whatsAppError;
      note.setAttribute("data-level", "bad");
    } else if (state.whatsAppTo) {
      note.textContent = "Orders will open a chat to +" + state.whatsAppTo + ". That is what the customer messages.";
    }
  }

  byId("shop-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "api/shop", {
      name: byId("s-name").value,
      currencyCode: byId("s-currency").value,
      whatsApp: byId("s-whatsapp").value,
      offersPickup: byId("s-pickup").checked,
      offersDelivery: byId("s-delivery").checked,
      deliveryFee: byId("s-fee").value,
      minimumOrder: byId("s-min").value,
      note: byId("s-note").value,
      pickupNote: byId("s-pickup-note").value,
      deliveryNote: byId("s-delivery-note").value
    }).then(function (fresh) {
      state = fresh;
      renderAll();
      flash("Settings saved.", "ok");
    }).catch(fail);
  });

  /* ---------- share & data ---------- */

  function drawShare() {
    byId("data-file-full").textContent = state.dataFile;
    byId("data-file").textContent = state.dataFile;
    byId("data-file").setAttribute("title", state.dataFile);
  }

  /* ---------- wiring ---------- */

  function fillCategoryDatalist() {
    var data = byId("cat-options");
    clear(data);
    var seen = {};
    state.products.forEach(function (p) {
      if (p.category && !seen[p.category]) {
        seen[p.category] = true;
        var o = document.createElement("option");
        o.value = p.category;
        data.appendChild(o);
      }
    });
  }

  function renderAll() {
    priceUnitHint();
    fillCategoryDatalist();
    drawStorefront();
    drawCatWarn();
    drawCatList();
    drawSettings();
    drawShare();
  }

  function refresh() {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      renderAll();
    });
  }

  api("GET", "api/state")
    .then(function (fresh) {
      state = fresh;
      renderAll();
    })
    .catch(function (err) {
      flash("The tool could not be reached: " + (err.message || err), "bad");
    });
})();
