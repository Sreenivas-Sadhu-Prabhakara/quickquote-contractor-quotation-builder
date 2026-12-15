/* QuickQuote — the local interface.
 *
 * Every rule lives in the Go package behind /api: the geometry, the norms, the
 * expansion, the rounding and the totals. This file reads the answers and draws
 * them. It works nothing out for itself, so there is no second copy of the
 * arithmetic to drift out of step with the one that is tested.
 *
 * Nothing here parses a number with parseFloat either. Quantities, money,
 * factors and percentages all travel as integers — thousandths, minor units,
 * millionths and basis points — and are turned into text digit by digit, so
 * the screen cannot show a figure the engine is not holding.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a room name or a term is whatever the contractor typed, and it goes into the
 * page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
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
        if (!response.ok) {
          var message = (payload && payload.error) || ("the tool returned " + response.status);
          if (payload && payload.blockers && payload.blockers.length) {
            message += ": " + payload.blockers.join(" ");
          }
          throw new Error(message);
        }
        return payload;
      });
    });
  }

  /* ---------- integers in, text out ---------- */

  // scaled turns a typed decimal into an integer count of 1/10^digits units,
  // or NaN if it is not a number this tool will hold.
  function scaled(text, digits) {
    var raw = String(text === undefined || text === null ? "" : text).trim().replace(/,/g, "").replace(/\s/g, "");
    if (raw === "") return 0;
    if (!/^\d*(\.\d*)?$/.test(raw) || raw === ".") return NaN;
    var parts = raw.split(".");
    var whole = parts[0] === "" ? "0" : parts[0];
    var frac = parts.length > 1 ? parts[1] : "";
    if (frac.length > digits) return NaN;
    while (frac.length < digits) frac += "0";
    var value = Number(whole) * Math.pow(10, digits) + Number(frac === "" ? "0" : frac);
    return Number.isSafeInteger(value) ? value : NaN;
  }

  // fixed writes an integer count of 1/10^digits units with every place shown.
  function fixed(value, digits) {
    var sign = value < 0 ? "-" : "";
    var magnitude = Math.abs(Math.round(value));
    var scale = Math.pow(10, digits);
    var whole = String(Math.floor(magnitude / scale));
    if (digits === 0) return sign + whole;
    var frac = String(magnitude % scale);
    while (frac.length < digits) frac = "0" + frac;
    return sign + whole + "." + frac;
  }

  // trimmed drops the trailing zeros, for places where "2" reads better.
  function trimmed(value, digits) {
    var text = fixed(value, digits);
    if (text.indexOf(".") < 0) return text;
    return text.replace(/0+$/, "").replace(/\.$/, "");
  }

  function group(digits) { return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ","); }

  // money writes minor units as major units with two places and thousands
  // separators, by string surgery — never by dividing.
  function money(minor) {
    var text = fixed(minor, 2);
    var negative = text.charAt(0) === "-";
    if (negative) text = text.slice(1);
    var parts = text.split(".");
    return (negative ? "-" : "") + group(parts[0]) + "." + parts[1];
  }

  function qty(value) { return trimmed(value, 3); }
  function factorText(value) { return trimmed(value, 6); }
  function percent(bp) { return trimmed(bp, 2); }

  var SYMBOL = { INR: "₹", PHP: "₱" };
  function currencyLabel() {
    var code = (state && state.currency) || "INR";
    return (SYMBOL[code] || "") + " " + code;
  }
  function amount(minor) { return (SYMBOL[(state && state.currency) || "INR"] || "") + money(minor); }

  /* ---------- state ---------- */

  var state = null;     // the last /api/state payload
  var priced = null;    // the last /api/quote payload
  var activeTab = "quote";

  function job() { return state && state.job ? state.job : null; }

  function refresh(payload) {
    state = payload;
    byId("data-file").textContent = payload.dataFile;
    byId("rounding-note").textContent = payload.rounding + " " + payload.basis;
    byId("data-note").textContent =
      "Everything is in one file: " + payload.dataFile + ". It holds your rate card, your norms and every quotation, " +
      "and it is written so that only your own user account can read it. Anyone who can read that file can read your prices. " +
      "Back it up by copying it. Nothing is sent anywhere: this tool makes no outbound network connection at all.";
    renderJobs();
    renderRooms();
    renderPackages();
    renderRates();
    renderNorms();
    renderTerms();
    renderSettings();
    return reprice();
  }

  function load() { return api("GET", "/api/state").then(refresh).catch(fail); }

  function reprice() {
    if (!job()) {
      priced = null;
      renderQuote();
      renderMeasures();
      renderPrintout();
      return Promise.resolve();
    }
    return api("GET", "/api/quote?ref=" + encodeURIComponent(job().ref))
      .then(function (payload) {
        priced = payload;
        renderQuote();
        renderMeasures();
        renderPrintout();
      })
      .catch(fail);
  }

  function saveJob(next) {
    return api("PUT", "/api/job", next || job()).then(refresh).catch(function (err) {
      fail(err);
      return load();
    });
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    activeTab = name;
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].getAttribute("data-tab") === name ? "true" : "false");
    }
    var panels = document.querySelectorAll(".panel");
    for (var j = 0; j < panels.length; j++) {
      panels[j].hidden = panels[j].id !== "panel-" + name;
    }
  }

  /* ---------- the quotation picker ---------- */

  function renderJobs() {
    var pick = byId("job-pick");
    clear(pick);
    if (!state.jobs.length) {
      pick.appendChild(el("option", null, "— no quotation yet —"));
      pick.disabled = true;
      return;
    }
    pick.disabled = false;
    state.jobs.forEach(function (summary) {
      var option = el("option", null,
        summary.ref + (summary.client ? " · " + summary.client : "") + " · " + summary.status);
      option.value = summary.ref;
      if (summary.ref === state.currentRef) option.selected = true;
      pick.appendChild(option);
    });
  }

  /* ---------- the quotation panel ---------- */

  function renderQuote() {
    var status = byId("quote-status");
    var problems = byId("quote-problems");
    var body = byId("quote-table").querySelector("tbody");
    var totals = byId("quote-totals");
    clear(status); clear(problems); clear(body); clear(totals);

    byId("btn-issue").disabled = !priced;
    byId("btn-print").disabled = !priced;
    byId("btn-csv").disabled = !priced;

    if (!priced) {
      byId("quote-empty").hidden = false;
      byId("quote-empty").textContent = state.jobs.length
        ? "Open a quotation above."
        : "No quotation yet. Give one a reference above and press Add.";
      return;
    }

    var e = priced.expansion;
    var strip = el("div", "status");
    strip.appendChild(el("span", "stamp " + (priced.job.status === "issued" ? "issued" : "draft"),
      priced.job.status === "issued" ? "Issued " + priced.job.issuedOn : "Draft"));
    if (!e.complete) strip.appendChild(el("span", "stamp bad", e.totals.unpriceable + " line(s) not priced"));
    if (e.demoFigures) strip.appendChild(el("span", "stamp bad", "demonstration figures"));
    strip.appendChild(el("span", "pill", e.lines.length + " lines · measured in " +
      (e.system === "imperial" ? "feet" : "metres") + " · " + currencyLabel()));
    status.appendChild(strip);

    if (e.issueBlockers.length) {
      status.appendChild(el("p", "hint", "This quotation is a draft because:"));
      var why = el("ul", "whylist");
      e.issueBlockers.forEach(function (text) { why.appendChild(el("li", null, text)); });
      status.appendChild(why);
    }

    if (e.totals.discrepancies && e.totals.discrepancies.length) {
      e.totals.discrepancies.forEach(function (text) {
        var box = el("div", "problem blocking");
        box.appendChild(el("span", "pw", "Arithmetic fault in this tool — do not use these figures"));
        box.appendChild(el("span", "pm", text));
        problems.appendChild(box);
      });
    }
    e.problems.forEach(function (problem) {
      var box = el("div", "problem" + (problem.severity === "blocking" ? " blocking" : ""));
      box.appendChild(el("span", "pw", problem.where));
      box.appendChild(el("span", "pm", problem.message));
      if (problem.fix) box.appendChild(el("span", "pf", problem.fix));
      problems.appendChild(box);
    });

    byId("quote-empty").hidden = e.lines.length > 0;

    var lastGroup = "";
    e.lines.forEach(function (line) {
      var heading = line.room + " — " + line.packageName;
      if (heading !== lastGroup) {
        lastGroup = heading;
        var groupRow = el("tr", "grp");
        var groupCell = el("td", null, heading);
        groupCell.colSpan = 6;
        groupRow.appendChild(groupCell);
        body.appendChild(groupRow);
      }
      var row = el("tr", line.blocked ? "blocked" : null);
      row.appendChild(el("td", "num", line.seq));
      var desc = el("td", "desc");
      desc.appendChild(el("span", "ttl", line.label));
      desc.appendChild(el("span", "src", line.derivation.steps.join(" · ")));
      (line.flags || []).forEach(function (text) { desc.appendChild(el("span", "flag", "⚠ " + text)); });
      if (line.blocked) desc.appendChild(el("span", "src", "NOT PRICED: " + line.blocked));
      row.appendChild(desc);
      row.appendChild(el("td", "num", line.blocked ? "—" : qty(line.qty)));
      row.appendChild(el("td", null, line.unit));
      row.appendChild(el("td", "num", line.rateSet ? money(line.rate) : "no rate"));
      row.appendChild(el("td", "num", line.rateSet && !line.blocked ? money(line.amount) : "—"));
      body.appendChild(row);
    });

    if (!e.lines.length) return;

    // A total of nought is not a total. When nothing on the quotation could be
    // priced, the figure is absent and the page says why, rather than showing
    // a tidy zero that reads like a real answer.
    if (e.totals.priced === 0) {
      var none = el("div", "problem blocking");
      none.appendChild(el("span", "pw", "No total"));
      none.appendChild(el("span", "pm",
        "Not one line on this quotation could be priced, so there is no total to show. Fill in the figures and rates named above."));
      totals.appendChild(none);
      return;
    }

    var wrap = el("div", "totals");
    var table = el("table");
    function totalRow(label, value, className) {
      var row = el("tr", className);
      row.appendChild(el("td", null, label));
      row.appendChild(el("td", "num", value));
      table.appendChild(row);
    }
    if (!e.complete) {
      totalRow("These totals cover only the lines that could be priced", "", "band");
    }
    e.totals.byKind.forEach(function (groupTotal) {
      totalRow(groupTotal.label + " (" + groupTotal.lines + ")", amount(groupTotal.amount), "band");
    });
    totalRow("Subtotal", amount(e.totals.subtotal));
    e.totals.taxBuckets.forEach(function (bucket) {
      totalRow("Tax on " + bucket.label.toLowerCase() + " at " + percent(bucket.rate) + "% of " + amount(bucket.base),
        amount(bucket.tax), "band");
    });
    totalRow("Tax", amount(e.totals.taxTotal));
    totalRow("Total", amount(e.totals.total), "big");
    if (e.totals.advanceBP > 0) {
      totalRow("Advance on acceptance (" + percent(e.totals.advanceBP) + "%)", amount(e.totals.advance));
      totalRow("Balance", amount(e.totals.balance));
    }
    wrap.appendChild(table);
    totals.appendChild(wrap);
  }

  /* ---------- rooms ---------- */

  function numberField(labelText, value, digits, onChange) {
    // A <label> wrapping the input, not a <span> beside it: the name has to be
    // associated with the control or a screen reader reads an unnamed box.
    var holder = el("label");
    holder.appendChild(el("span", "lbl", labelText));
    var input = el("input");
    input.type = "text";
    input.inputMode = "decimal";
    input.value = value === null || value === undefined ? "" : trimmed(value, digits);
    input.addEventListener("change", function () {
      var parsed = scaled(input.value, digits);
      if (Number.isNaN(parsed)) {
        fail(new Error("“" + input.value + "” is not a number this tool will hold for " + labelText.toLowerCase() +
          " (at most " + digits + " decimal places)."));
        return;
      }
      onChange(parsed);
    });
    holder.appendChild(input);
    return holder;
  }

  function textField(labelText, value, onChange) {
    var holder = el("label");
    holder.appendChild(el("span", "lbl", labelText));
    var input = el("input");
    input.type = "text";
    input.maxLength = 300;
    input.value = value || "";
    input.addEventListener("change", function () { onChange(input.value); });
    holder.appendChild(input);
    return holder;
  }

  function removeButton(title, onClick) {
    var button = el("button", "x", "Remove");
    button.type = "button";
    button.title = title;
    button.addEventListener("click", onClick);
    return button;
  }

  function renderRooms() {
    var list = byId("rooms-list");
    clear(list);
    byId("system").value = job() ? job().system : "metric";
    byId("system").disabled = !job();
    byId("room-add").disabled = !job();
    if (!job()) { list.appendChild(el("p", "empty", "Open a quotation first.")); return; }

    var unit = job().system === "imperial" ? "ft" : "m";
    job().rooms.forEach(function (room, roomIndex) {
      var card = el("div", "room");
      var head = el("h4");
      head.appendChild(document.createTextNode(room.name || "Room " + (roomIndex + 1)));
      card.appendChild(head);

      var top = el("div", "prow");
      top.appendChild(textField("Name", room.name, function (value) {
        room.name = value; saveJob();
      }));
      top.appendChild(numberField("Height (" + unit + ")", room.height, 3, function (value) {
        room.height = value; saveJob();
      }));
      top.appendChild(numberField("Identical rooms", room.count * 1000, 3, function (value) {
        room.count = Math.round(value / 1000); saveJob();
      }));
      top.appendChild(textField("Note", room.note, function (value) { room.note = value; saveJob(); }));
      top.appendChild(removeButton("Remove this room", function () {
        job().rooms.splice(roomIndex, 1);
        job().selections.forEach(function (selection) {
          selection.rooms = (selection.rooms || []).filter(function (name) { return name !== room.name; });
        });
        saveJob();
      }));
      card.appendChild(top);

      card.appendChild(el("p", "lbl", "Footprint — one rectangle, or several for a room that is not one"));
      var parts = el("div", "parts");
      (room.parts || []).forEach(function (part, partIndex) {
        var row = el("div", "prow");
        row.appendChild(textField("Label", part.label, function (value) { part.label = value; saveJob(); }));
        row.appendChild(numberField("Length (" + unit + ")", part.length, 3, function (value) {
          part.length = value; saveJob();
        }));
        row.appendChild(numberField("Width (" + unit + ")", part.width, 3, function (value) {
          part.width = value; saveJob();
        }));
        row.appendChild(numberField(partIndex === 0 ? "Shared edge (none)" : "Shared edge (" + unit + ")",
          part.joinLength, 3, function (value) { part.joinLength = value; saveJob(); }));
        row.appendChild(removeButton("Remove this part", function () {
          room.parts.splice(partIndex, 1); saveJob();
        }));
        parts.appendChild(row);
      });
      card.appendChild(parts);
      var addPart = el("button", "x", "Add a part");
      addPart.type = "button";
      addPart.addEventListener("click", function () {
        room.parts.push({ label: "", length: 0, width: 0, joinLength: 0 });
        saveJob();
      });
      card.appendChild(addPart);

      card.appendChild(el("p", "lbl", "Openings — doors, windows and anything else in the wall"));
      var openings = el("div", "openings");
      (room.openings || []).forEach(function (opening, openingIndex) {
        var row = el("div", "orow");
        row.appendChild(textField("Label", opening.label, function (value) { opening.label = value; saveJob(); }));
        row.appendChild(numberField("How many", opening.count * 1000, 3, function (value) {
          opening.count = Math.round(value / 1000); saveJob();
        }));
        row.appendChild(numberField("Width (" + unit + ")", opening.width, 3, function (value) {
          opening.width = value; saveJob();
        }));
        row.appendChild(numberField("Height (" + unit + ")", opening.height, 3, function (value) {
          opening.height = value; saveJob();
        }));
        var deduct = el("label");
        deduct.appendChild(el("span", "lbl", "Deduct"));
        var box = el("input");
        box.type = "checkbox";
        box.checked = !!opening.deduct;
        box.title = "Take this opening out of the wall area. Whether a small opening comes out at all is your call and " +
          "your contract's — in India, read IS 1200 before deciding. This tool holds no threshold.";
        box.addEventListener("change", function () { opening.deduct = box.checked; saveJob(); });
        deduct.appendChild(box);
        row.appendChild(deduct);
        row.appendChild(removeButton("Remove this opening", function () {
          room.openings.splice(openingIndex, 1); saveJob();
        }));
        openings.appendChild(row);
      });
      card.appendChild(openings);
      var addOpening = el("button", "x", "Add an opening");
      addOpening.type = "button";
      addOpening.addEventListener("click", function () {
        room.openings.push({ label: "", count: 1, width: 0, height: 0, deduct: true });
        saveJob();
      });
      card.appendChild(addOpening);

      list.appendChild(card);
    });

    if (!job().rooms.length) {
      list.appendChild(el("p", "empty", "No rooms measured yet."));
    }
    renderMeasures();
  }

  // The measured figures come from the expansion, which is fetched after the
  // rooms are drawn, so they are drawn again when it arrives.
  function renderMeasures() {
    var measures = byId("measures");
    if (!measures) return;
    clear(measures);
    if (!priced || !priced.expansion.measures.length) return;
    measures.appendChild(el("h3", "sub", "What that measures out to"));
    priced.expansion.measures.forEach(function (m) {
      var card = el("div", "room");
      card.appendChild(el("h4", null, m.room + (m.count > 1 ? " × " + m.count : "")));
      var working = el("ul", "working");
      m.working.forEach(function (step) { working.appendChild(el("li", null, step)); });
      working.appendChild(el("li", null, "floor / ceiling " + qty(m.floorArea) + " " + m.areaUnit +
        " · wall run " + qty(m.perimeter) + " " + m.lengthUnit +
        " · wall net " + qty(m.wallNetArea) + " " + m.areaUnit));
      card.appendChild(working);
      measures.appendChild(card);
    });
  }

  /* ---------- work packages ---------- */

  function renderPackages() {
    var list = byId("packages-list");
    clear(list);
    if (!job()) { list.appendChild(el("p", "empty", "Open a quotation first.")); return; }

    state.packages.forEach(function (pkg) {
      var chosenIndex = -1;
      job().selections.forEach(function (selection, index) {
        if (selection.packageCode === pkg.code) chosenIndex = index;
      });
      var chosen = chosenIndex >= 0 ? job().selections[chosenIndex] : null;

      var card = el("div", "pkg" + (chosen ? " on" : ""));
      var label = el("label", "check");
      var box = el("input");
      box.type = "checkbox";
      box.checked = !!chosen;
      box.addEventListener("change", function () {
        if (box.checked) {
          job().selections.push({ packageCode: pkg.code, rooms: [], times: 1, note: "" });
        } else {
          job().selections.splice(chosenIndex, 1);
        }
        saveJob();
      });
      label.appendChild(box);
      label.appendChild(document.createTextNode(pkg.name));
      card.appendChild(label);
      card.appendChild(el("p", "d", pkg.description + " Quantified against the " + baseLabel(pkg.base) + "."));

      var components = pkg.components.map(function (component) {
        var bits = [component.label + " (" + component.unit + ")"];
        if (component.normKey) bits.push("norm " + component.normKey);
        if (component.wastageKey) bits.push("wastage " + component.wastageKey);
        return bits.join(", ");
      });
      card.appendChild(el("p", "comp", components.join(" | ")));

      if (chosen) {
        var opts = el("div", "opts");
        var roomPick = el("div", "field");
        roomPick.appendChild(el("label", null, "Rooms — none ticked means every room"));
        job().rooms.forEach(function (room) {
          var roomLabel = el("label", "check");
          var roomBox = el("input");
          roomBox.type = "checkbox";
          roomBox.checked = (chosen.rooms || []).indexOf(room.name) >= 0;
          roomBox.addEventListener("change", function () {
            chosen.rooms = chosen.rooms || [];
            if (roomBox.checked) chosen.rooms.push(room.name);
            else chosen.rooms = chosen.rooms.filter(function (name) { return name !== room.name; });
            saveJob();
          });
          roomLabel.appendChild(roomBox);
          roomLabel.appendChild(document.createTextNode(room.name));
          roomPick.appendChild(roomLabel);
        });
        opts.appendChild(roomPick);

        if (pkg.repeatLabel) {
          var repeat = el("div", "field");
          repeat.appendChild(el("label", null, pkg.repeatLabel.charAt(0).toUpperCase() + pkg.repeatLabel.slice(1)));
          var holder = el("div", "inp");
          var input = el("input");
          input.type = "number";
          input.min = "1";
          input.max = "20";
          input.step = "1";
          input.value = chosen.times || 1;
          input.addEventListener("change", function () {
            chosen.times = Math.max(1, Math.round(Number(input.value) || 1));
            saveJob();
          });
          holder.appendChild(input);
          repeat.appendChild(holder);
          opts.appendChild(repeat);
        }
        card.appendChild(opts);
      }
      list.appendChild(card);
    });
  }

  function baseLabel(code) {
    var found = code;
    state.bases.forEach(function (base) { if (base.code === code) found = base.label; });
    return found;
  }

  /* ---------- the rate card ---------- */

  function renderRates() {
    var body = byId("rates-table").querySelector("tbody");
    clear(body);
    state.rates.forEach(function (item) {
      var row = el("tr");
      var name = el("td");
      name.appendChild(el("span", "ttl", item.label));
      name.appendChild(el("span", "src", item.code));
      row.appendChild(name);
      row.appendChild(el("td", null, item.kind));
      row.appendChild(el("td", null, item.unit));

      var rateCell = el("td", "num");
      var rateInput = el("input");
      rateInput.type = "text";
      rateInput.inputMode = "decimal";
      rateInput.value = item.priced ? fixed(item.rate, 2) : "";
      rateInput.placeholder = "not set";
      rateInput.addEventListener("change", function () {
        var parsed = scaled(rateInput.value, 2);
        if (Number.isNaN(parsed)) {
          fail(new Error("“" + rateInput.value + "” is not an amount: give it to at most two decimal places."));
          return;
        }
        putRate({ code: item.code, label: item.label, kind: item.kind, unit: item.unit,
          rate: parsed, priced: true, note: item.note, setOn: state.today });
      });
      rateCell.appendChild(rateInput);
      row.appendChild(rateCell);

      var pricedCell = el("td");
      var pricedBox = el("input");
      pricedBox.type = "checkbox";
      pricedBox.checked = !!item.priced;
      pricedBox.title = "A blank rate stops the quotation by name. A rate of nought that is ticked is a real rate — " +
        "the client is supplying this material.";
      pricedBox.addEventListener("change", function () {
        putRate({ code: item.code, label: item.label, kind: item.kind, unit: item.unit,
          rate: item.rate, priced: pricedBox.checked, note: item.note, setOn: state.today });
      });
      pricedCell.appendChild(pricedBox);
      row.appendChild(pricedCell);

      var noteCell = el("td");
      var noteInput = el("input");
      noteInput.type = "text";
      noteInput.maxLength = 300;
      noteInput.value = item.note || "";
      noteInput.addEventListener("change", function () {
        putRate({ code: item.code, label: item.label, kind: item.kind, unit: item.unit,
          rate: item.rate, priced: item.priced, note: noteInput.value, setOn: item.setOn });
      });
      noteCell.appendChild(noteInput);
      row.appendChild(noteCell);

      row.appendChild(el("td", null, item.setOn || ""));
      body.appendChild(row);
    });
  }

  function putRate(item) {
    return api("PUT", "/api/rate", item).then(refresh).catch(fail);
  }

  /* ---------- the norms ---------- */

  function renderNorms() {
    var list = byId("norms-list");
    clear(list);
    state.norms.forEach(function (norm) {
      var set = norm.value > 0;
      var className = "norm " + (norm.verified ? "ok" : (set ? "unverified" : "unset"));
      var card = el("div", className);
      card.appendChild(el("h4", null, norm.label));
      card.appendChild(el("p", "q", norm.question));

      var unitText = norm.kind === "wastage"
        ? "a fraction: enter 0.08 for eight per cent"
        : (norm.kind === "coverage"
          ? norm.baseUnit + " covered per " + norm.itemUnit
          : norm.itemUnit + " per " + norm.baseUnit);
      card.appendChild(el("p", "meta", norm.key + " · " + unitText));

      var grid = el("div", "grid");
      var valueField = el("div", "field");
      valueField.appendChild(el("label", null, "Your figure"));
      var valueHolder = el("div", "inp");
      var valueInput = el("input");
      valueInput.type = "text";
      valueInput.inputMode = "decimal";
      valueInput.value = set ? factorText(norm.value) : "";
      valueInput.placeholder = "not set";
      valueInput.addEventListener("change", function () {
        var parsed = scaled(valueInput.value, 6);
        if (Number.isNaN(parsed)) {
          fail(new Error("“" + valueInput.value + "” is not a figure: give it to at most six decimal places."));
          return;
        }
        putNorm(norm, { value: parsed, setOn: state.today });
      });
      valueHolder.appendChild(valueInput);
      valueField.appendChild(valueHolder);
      grid.appendChild(valueField);

      var sourceField = el("div", "field");
      sourceField.appendChild(el("label", null, "Where it came from"));
      var sourceHolder = el("div", "inp");
      var sourceInput = el("input");
      sourceInput.type = "text";
      sourceInput.maxLength = 300;
      sourceInput.value = norm.source || "";
      sourceInput.placeholder = "the data sheet and its revision, or your own measurement";
      sourceInput.addEventListener("change", function () { putNorm(norm, { source: sourceInput.value }); });
      sourceHolder.appendChild(sourceInput);
      sourceField.appendChild(sourceHolder);
      grid.appendChild(sourceField);
      card.appendChild(grid);

      var confirm = el("label", "check");
      var confirmBox = el("input");
      confirmBox.type = "checkbox";
      confirmBox.checked = !!norm.verified;
      confirmBox.addEventListener("change", function () { putNorm(norm, { verified: confirmBox.checked }); });
      confirm.appendChild(confirmBox);
      confirm.appendChild(document.createTextNode(
        "This is my own figure and it is current. (Until this is ticked, every line using it is flagged and the quotation stays a draft.)"));
      card.appendChild(confirm);

      if (!norm.verified && set) {
        card.appendChild(el("p", "meta", "Unconfirmed" + (norm.source ? " — " + norm.source : "")));
      }
      if (!set) {
        card.appendChild(el("p", "meta",
          "Not set. Any line that needs this figure is reported by name and is not priced — it is never priced at nought."));
      }
      list.appendChild(card);
    });
  }

  function putNorm(norm, changes) {
    var next = {
      key: norm.key, label: norm.label, kind: norm.kind, value: norm.value,
      itemUnit: norm.itemUnit, baseUnit: norm.baseUnit, question: norm.question,
      source: norm.source, verified: norm.verified, setOn: norm.setOn
    };
    Object.keys(changes).forEach(function (key) { next[key] = changes[key]; });
    return api("PUT", "/api/norm", next).then(refresh).catch(fail);
  }

  /* ---------- terms, advance and tax ---------- */

  function renderTerms() {
    var profile = byId("tax-profile");
    clear(profile);
    var rates = byId("tax-rates");
    var timeline = byId("timeline-list");
    var terms = byId("terms-list");
    clear(rates); clear(timeline); clear(terms);

    if (!job()) {
      byId("tax-instrument").textContent = "Open a quotation first.";
      return;
    }
    var current = job().tax;

    state.taxProfiles.forEach(function (option) {
      var node = el("option", null, option.label);
      node.value = option.code;
      if (option.code === current.code) node.selected = true;
      profile.appendChild(node);
    });
    profile.onchange = function () {
      state.taxProfiles.forEach(function (option) {
        if (option.code !== profile.value) return;
        job().tax.code = option.code;
        job().tax.label = option.label;
        job().tax.instrument = option.instrument;
        job().tax.note = option.note;
        job().tax.confirmed = false;
      });
      saveJob();
    };

    var instrument = byId("tax-instrument");
    clear(instrument);
    instrument.appendChild(el("p", null, current.instrument || ""));
    instrument.appendChild(el("p", null, current.note || state.checkNote));
    if (!current.confirmed) {
      instrument.appendChild(el("p", null,
        "Unconfirmed — this quotation prints stamped DRAFT and will not issue until you have confirmed the treatment."));
    }

    state.kinds.forEach(function (kind) {
      var field = el("div", "field");
      field.appendChild(el("label", null, kind.label));
      var holder = el("div", "inp has-suf");
      var input = el("input");
      input.type = "text";
      input.inputMode = "decimal";
      input.value = percent((current.rates && current.rates[kind.code]) || 0);
      input.addEventListener("change", function () {
        var parsed = scaled(input.value, 2);
        if (Number.isNaN(parsed)) {
          fail(new Error("“" + input.value + "” is not a percentage."));
          return;
        }
        job().tax.rates = job().tax.rates || {};
        job().tax.rates[kind.code] = parsed;
        job().tax.confirmed = false;
        saveJob();
      });
      holder.appendChild(input);
      holder.appendChild(el("span", "suf", "%"));
      field.appendChild(holder);
      rates.appendChild(field);
    });

    byId("tax-source").value = current.source || "";
    byId("tax-source").onchange = function () { job().tax.source = byId("tax-source").value; saveJob(); };
    byId("tax-confirmed").checked = !!current.confirmed;
    byId("tax-confirmed").onchange = function () { job().tax.confirmed = byId("tax-confirmed").checked; saveJob(); };
    byId("tax-reverse").checked = !!current.reverseCharge;
    byId("tax-reverse").onchange = function () { job().tax.reverseCharge = byId("tax-reverse").checked; saveJob(); };

    byId("advance").value = percent(job().advanceBP || 0);
    byId("advance").onchange = function () {
      var parsed = scaled(byId("advance").value, 2);
      if (Number.isNaN(parsed)) { fail(new Error("the advance is not a percentage")); return; }
      job().advanceBP = parsed;
      saveJob();
    };
    byId("valid-days").value = job().validDays || 0;
    byId("valid-days").onchange = function () {
      job().validDays = Math.max(0, Math.round(Number(byId("valid-days").value) || 0));
      saveJob();
    };
    byId("quoted-on").value = job().quotedOn || "";
    byId("quoted-on").onchange = function () { job().quotedOn = byId("quoted-on").value; saveJob(); };

    (job().timeline || []).forEach(function (step, index) {
      var row = el("div", "prow");
      row.appendChild(textField("Step", step.label, function (value) { step.label = value; saveJob(); }));
      row.appendChild(textField("When", step.when, function (value) { step.when = value; saveJob(); }));
      row.appendChild(el("div"));
      row.appendChild(el("div"));
      row.appendChild(removeButton("Remove this step", function () {
        job().timeline.splice(index, 1); saveJob();
      }));
      timeline.appendChild(row);
    });

    (job().terms || []).forEach(function (term, index) {
      var row = el("div", "prow");
      var field = el("label");
      field.appendChild(el("span", "lbl", "Term " + (index + 1)));
      var box = el("textarea");
      box.rows = 2;
      box.maxLength = 2000;
      box.value = term;
      box.addEventListener("change", function () { job().terms[index] = box.value; saveJob(); });
      field.appendChild(box);
      row.appendChild(field);
      row.appendChild(el("div"));
      row.appendChild(el("div"));
      row.appendChild(el("div"));
      row.appendChild(removeButton("Remove this term", function () {
        job().terms.splice(index, 1); saveJob();
      }));
      terms.appendChild(row);
    });

    byId("timeline-add").disabled = false;
    byId("terms-add").disabled = false;
  }

  /* ---------- your details ---------- */

  function renderSettings() {
    byId("c-name").value = state.contractor.name || "";
    byId("c-contact").value = state.contractor.contact || "";
    byId("c-reg").value = state.contractor.registration || "";
    byId("c-address").value = state.contractor.address || "";
    byId("c-footer").value = state.footer || "";
    byId("currency").value = state.currency || "INR";

    var has = !!job();
    ["cl-name", "cl-contact", "cl-site", "cl-reg", "cl-scope"].forEach(function (id) { byId(id).disabled = !has; });
    byId("job-delete").disabled = !has;
    if (!has) return;

    byId("cl-name").value = job().client.name || "";
    byId("cl-contact").value = job().client.contact || "";
    byId("cl-reg").value = job().client.registration || "";
    byId("cl-site").value = job().site || "";
    byId("cl-scope").value = job().scope || "";
    byId("cl-name").onchange = function () { job().client.name = byId("cl-name").value; saveJob(); };
    byId("cl-contact").onchange = function () { job().client.contact = byId("cl-contact").value; saveJob(); };
    byId("cl-reg").onchange = function () { job().client.registration = byId("cl-reg").value; saveJob(); };
    byId("cl-site").onchange = function () { job().site = byId("cl-site").value; saveJob(); };
    byId("cl-scope").onchange = function () { job().scope = byId("cl-scope").value; saveJob(); };
  }

  /* ---------- the printed quotation ----------
   *
   * Laid out for A4 with 14 mm margins. The browser makes the PDF: there is no
   * PDF library in this tool and there is not going to be one. */

  function renderPrintout() {
    var out = byId("printout");
    clear(out);
    if (!priced) return;
    var e = priced.expansion;
    var j = priced.job;

    var head = el("div", "phead");
    var me = el("div", "me");
    me.appendChild(el("strong", null, priced.contractor.name || "Your business name"));
    if (priced.contractor.address) me.appendChild(el("span", null, priced.contractor.address));
    if (priced.contractor.contact) me.appendChild(el("span", null, priced.contractor.contact));
    if (priced.contractor.registration) me.appendChild(el("span", null, "Registration: " + priced.contractor.registration));
    head.appendChild(me);
    var doc = el("div", "doc");
    doc.appendChild(el("h1", null, "Quotation"));
    doc.appendChild(el("span", null, "No. " + j.ref));
    if (j.quotedOn) doc.appendChild(el("span", null, "Dated " + j.quotedOn));
    if (j.validDays) doc.appendChild(el("span", null, "Holds for " + j.validDays + " days from that date"));
    doc.appendChild(el("span", null, "Amounts in " + (e.currency || "INR")));
    head.appendChild(doc);
    out.appendChild(head);

    if (e.issueBlockers.length || j.status !== "issued") {
      var stamp = el("div", "pstamp");
      stamp.appendChild(document.createTextNode(
        e.issueBlockers.length ? "Draft — not for issue" : "Draft"));
      var why = el("span", "why");
      if (e.issueBlockers.length) {
        why.appendChild(el("div", null, "This quotation cannot be issued until:"));
        e.issueBlockers.forEach(function (text) { why.appendChild(el("div", null, "• " + text)); });
      } else {
        why.appendChild(el("div", null, "Everything on it is confirmed; mark it issued in the tool to drop this stamp."));
      }
      stamp.appendChild(why);
      out.appendChild(stamp);
    }
    if (!e.complete) {
      var gap = el("div", "pstamp");
      gap.appendChild(document.createTextNode("Incomplete — " + e.totals.unpriceable + " item(s) could not be priced"));
      var list = el("span", "why");
      e.lines.forEach(function (line) {
        if (line.blocked) list.appendChild(el("div", null, "• " + line.room + " — " + line.label + ": " + line.blocked));
      });
      list.appendChild(el("div", null, "The totals below cover only the items that could be priced."));
      gap.appendChild(list);
      out.appendChild(gap);
    }

    var parties = el("div", "pparties");
    var to = el("div");
    to.appendChild(el("h2", null, "Quotation for"));
    var toText = [j.client.name, j.client.address, j.client.contact,
      j.client.registration ? "Registration: " + j.client.registration : ""]
      .filter(function (bit) { return bit; }).join("\n");
    to.appendChild(el("p", null, toText || "—"));
    parties.appendChild(to);
    var about = el("div");
    about.appendChild(el("h2", null, "Work and site"));
    about.appendChild(el("p", null, [j.site, j.scope].filter(function (bit) { return bit; }).join("\n") || "—"));
    parties.appendChild(about);
    out.appendChild(parties);

    var table = el("table", "pq");
    var columns = el("colgroup");
    ["pq-col-seq", "", "pq-col-qty", "pq-col-unit", "pq-col-rate", "pq-col-amt"].forEach(function (className) {
      columns.appendChild(el("col", className));
    });
    table.appendChild(columns);
    var thead = el("thead");
    var headRow = el("tr");
    ["#", "Item, and how the quantity was arrived at", "Quantity", "Unit", "Rate", "Amount"].forEach(function (text) {
      headRow.appendChild(el("th", null, text));
    });
    thead.appendChild(headRow);
    table.appendChild(thead);

    var tbody = el("tbody");
    var lastGroup = "";
    e.lines.forEach(function (line) {
      var heading = line.room + " — " + line.packageName;
      if (heading !== lastGroup) {
        lastGroup = heading;
        var groupRow = el("tr", "grp");
        var groupCell = el("td", null, heading);
        groupCell.colSpan = 6;
        groupRow.appendChild(groupCell);
        tbody.appendChild(groupRow);
      }
      var row = el("tr", line.blocked ? "blocked" : null);
      row.appendChild(el("td", "n", line.seq));
      var desc = el("td", "desc");
      desc.appendChild(el("span", "ttl", line.label));
      desc.appendChild(el("span", "src", line.derivation.steps.join(" · ")));
      (line.flags || []).forEach(function (text) { desc.appendChild(el("span", "src", "Note: " + text)); });
      if (line.blocked) desc.appendChild(el("span", "src", "NOT PRICED — " + line.blocked));
      row.appendChild(desc);
      row.appendChild(el("td", "n", line.blocked ? "—" : qty(line.qty)));
      row.appendChild(el("td", null, line.blocked ? "" : line.unit));
      row.appendChild(el("td", "n", line.rateSet ? money(line.rate) : "—"));
      row.appendChild(el("td", "n", line.rateSet && !line.blocked ? money(line.amount) : "—"));
      tbody.appendChild(row);
    });
    table.appendChild(tbody);
    out.appendChild(table);

    var tail = el("div", "ptail");
    if (e.totals.priced === 0) {
      tail.appendChild(el("h2", null, "No total"));
      tail.appendChild(el("p", null,
        "Not one item on this quotation could be priced, so no total is shown. This sheet is a working document, not an offer."));
      out.appendChild(tail);
      out.appendChild(printFooter(priced, e));
      return;
    }
    var totals = el("table", "pt");
    function tailRow(label, value, className) {
      var row = el("tr", className);
      row.appendChild(el("td", null, label));
      row.appendChild(el("td", "n", value));
      totals.appendChild(row);
    }
    e.totals.byKind.forEach(function (groupTotal) { tailRow(groupTotal.label, money(groupTotal.amount)); });
    tailRow("Subtotal", money(e.totals.subtotal));
    e.totals.taxBuckets.forEach(function (bucket) {
      if (bucket.rate === 0 && bucket.tax === 0) return;
      tailRow(j.tax.label + " on " + bucket.label.toLowerCase() + " at " + percent(bucket.rate) + "%", money(bucket.tax));
    });
    if (e.totals.taxTotal > 0) tailRow("Tax", money(e.totals.taxTotal));
    tailRow("Total", money(e.totals.total), "big");
    if (e.totals.advanceBP > 0) {
      tailRow("Advance on acceptance (" + percent(e.totals.advanceBP) + "%)", money(e.totals.advance));
      tailRow("Balance", money(e.totals.balance));
    }
    tail.appendChild(totals);

    if (j.tax.reverseCharge) {
      tail.appendChild(el("h2", null, "Tax"));
      tail.appendChild(el("p", null, "The client accounts for the tax on this supply."));
    }

    if ((j.timeline || []).length) {
      tail.appendChild(el("h2", null, "Timeline"));
      var timeTable = el("table", "ptime");
      j.timeline.forEach(function (step) {
        var row = el("tr");
        row.appendChild(el("td", null, step.label));
        row.appendChild(el("td", "w", step.when));
        timeTable.appendChild(row);
      });
      tail.appendChild(timeTable);
    }

    if ((j.terms || []).length) {
      tail.appendChild(el("h2", null, "Terms"));
      var termList = el("ol");
      j.terms.forEach(function (term) { termList.appendChild(el("li", null, term)); });
      tail.appendChild(termList);
    }
    out.appendChild(tail);

    out.appendChild(printFooter(priced, e));
  }

  function printFooter(payload, e) {
    var foot = el("div", "pfoot");
    if (payload.footer) foot.appendChild(el("p", null, payload.footer));
    foot.appendChild(el("p", null, "Measured in " + (e.system === "imperial" ? "feet and square feet" : "metres and square metres") +
      ". Quantities are derived from the dimensions recorded above; if the measurements on site differ, the quantities and the price change with them."));
    foot.appendChild(el("p", null, e.rounding));
    foot.appendChild(el("p", null, e.totals.basis));
    if (e.unverifiedNorms.length) {
      foot.appendChild(el("p", null, "Figures not yet confirmed by the contractor: " + e.unverifiedNorms.join(", ") + "."));
    }
    foot.appendChild(el("p", null, "Prepared " + payload.preparedOn +
      " with QuickQuote, an Open MSME tool. This is a quotation, not an invoice or a tax document."));
    return foot;
  }

  /* ---------- wiring ---------- */

  function wire() {
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      (function (button) {
        button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
      })(buttons[i]);
    }

    byId("job-pick").addEventListener("change", function () {
      api("POST", "/api/job/current?ref=" + encodeURIComponent(byId("job-pick").value))
        .then(refresh).catch(fail);
    });
    byId("job-add").addEventListener("click", function () {
      var ref = byId("job-new").value.trim();
      if (!ref) { fail(new Error("give the quotation a reference of your own first")); return; }
      api("POST", "/api/job?ref=" + encodeURIComponent(ref)).then(function (payload) {
        byId("job-new").value = "";
        flash("Quotation " + ref + " started. Measure a room next.", "ok");
        return refresh(payload);
      }).catch(fail);
    });
    byId("job-delete").addEventListener("click", function () {
      if (!job()) return;
      if (!window.confirm("Delete quotation " + job().ref + "? This cannot be undone.")) return;
      api("DELETE", "/api/job?ref=" + encodeURIComponent(job().ref)).then(refresh).catch(fail);
    });

    byId("system").addEventListener("change", function () {
      if (!job()) return;
      job().system = byId("system").value;
      flash("The dimensions already entered are now read as " +
        (job().system === "imperial" ? "feet" : "metres") + ". Check them.", "bad");
      saveJob();
    });
    byId("room-add").addEventListener("click", function () {
      if (!job()) return;
      job().rooms.push({
        name: "Room " + (job().rooms.length + 1), count: 1, height: 0,
        parts: [{ label: "", length: 0, width: 0, joinLength: 0 }], openings: [], note: ""
      });
      saveJob();
    });
    byId("timeline-add").addEventListener("click", function () {
      if (!job()) return;
      job().timeline.push({ label: "", when: "" });
      saveJob();
    });
    byId("terms-add").addEventListener("click", function () {
      if (!job()) return;
      job().terms.push("");
      saveJob();
    });

    byId("settings-save").addEventListener("click", function () {
      api("PUT", "/api/settings", {
        contractor: {
          name: byId("c-name").value, contact: byId("c-contact").value,
          address: byId("c-address").value, registration: byId("c-reg").value
        },
        footer: byId("c-footer").value,
        currency: byId("currency").value
      }).then(function (payload) {
        flash("Saved.", "ok");
        return refresh(payload);
      }).catch(fail);
    });

    byId("demo-load").addEventListener("click", function () {
      api("POST", "/api/figures?action=demo").then(function (payload) {
        flash("Demonstration figures loaded. They are made up, every line that uses one says so, and the quotation will not issue until you replace them.", "bad");
        return refresh(payload);
      }).catch(fail);
    });
    byId("demo-clear").addEventListener("click", function () {
      if (!window.confirm("Clear every figure and every price? The questions stay; the numbers go.")) return;
      api("POST", "/api/figures?action=clear").then(function (payload) {
        flash("Cleared.", "ok");
        return refresh(payload);
      }).catch(fail);
    });

    byId("btn-print").addEventListener("click", function () {
      renderPrintout();
      window.print();
    });
    byId("btn-csv").addEventListener("click", function () {
      if (!job()) return;
      window.location.href = "/api/quote.csv?ref=" + encodeURIComponent(job().ref);
    });
    byId("btn-issue").addEventListener("click", function () {
      if (!job()) return;
      api("POST", "/api/job/issue?ref=" + encodeURIComponent(job().ref)).then(function (payload) {
        flash("Recorded as issued on " + payload.issuedOn + ". Any change to the quantities, the rooms or the tax returns it to draft.", "ok");
        return load();
      }).catch(fail);
    });
  }

  wire();
  showTab(activeTab);
  load();
})();
