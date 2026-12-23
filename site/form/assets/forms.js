/* TonkaGo forms: browser pre-validation, double-submit guard,
   JavaScript check and captcha execution. The server validates
   everything again; this script only improves the experience. */
(function () {
  "use strict";
  if (window.__tonkagoForms) return;
  window.__tonkagoForms = true;

  var telPattern = /^\+?[0-9 ()\/.\-]{5,30}$/;

  function attr(el, name) {
    return el ? el.getAttribute(name) || "" : "";
  }

  function wrapperOf(el) {
    return el.closest(".tonkago-form-field");
  }

  function errorBoxOf(wrapper) {
    return wrapper ? wrapper.querySelector(".tonkago-form-error") : null;
  }

  function show(wrapper, text) {
    if (!wrapper) return;
    var box = errorBoxOf(wrapper);
    wrapper.classList.toggle("is-invalid", !!text);
    wrapper.querySelectorAll("input,select,textarea").forEach(function (input) {
      if (text) input.setAttribute("aria-invalid", "true");
      else input.removeAttribute("aria-invalid");
    });
    if (box) {
      box.textContent = text;
      box.hidden = !text;
    }
  }

  function messageFor(el, code) {
    var holder = el.matches("[data-msg-" + code + "]") ? el : el.closest("[data-msg-" + code + "]");
    return attr(holder, "data-msg-" + code) || el.validationMessage || "";
  }

  // checkInput returns the error text of one input or "".
  function checkInput(el) {
    if (el.disabled || el.type === "hidden") return "";
    if (el.type === "file") return checkFiles(el);
    var value = (el.value || "").trim();
    var v = el.validity;
    if (v.valueMissing || (el.required && value === "" && el.type !== "checkbox" && el.type !== "radio")) {
      return messageFor(el, "required");
    }
    if (value === "") return "";
    if (v.typeMismatch || v.badInput) return messageFor(el, el.type);
    if (el.type === "email" && value.indexOf(".", value.lastIndexOf("@")) < 0) return messageFor(el, "email");
    if (el.type === "tel" && !telPattern.test(value)) return messageFor(el, "tel");
    if (v.tooShort) return messageFor(el, "min_len");
    if (v.tooLong) return messageFor(el, "max_len");
    if (v.rangeUnderflow) return messageFor(el, "min");
    if (v.rangeOverflow) return messageFor(el, "max");
    var pattern = attr(el, "data-pattern");
    if (pattern) {
      try {
        if (!new RegExp("^(?:" + pattern + ")$", "u").test(value)) return messageFor(el, "pattern");
      } catch (e) {
        /* RE2-only syntax: the server checks it */
      }
    }
    return "";
  }

  // checkFiles mirrors the server limits: count, size, extension.
  function checkFiles(el) {
    var files = el.files || [];
    if (el.required && files.length === 0) return messageFor(el, "required");
    var maxFiles = parseInt(attr(el, "data-max-files"), 10) || 1;
    var maxSize = parseInt(attr(el, "data-max-size"), 10) || 0;
    var accepted = attr(el, "accept").toLowerCase().split(",");
    if (files.length > maxFiles) return attr(el, "data-msg-file_count");
    for (var i = 0; i < files.length; i++) {
      var name = files[i].name.toLowerCase();
      var dot = name.lastIndexOf(".");
      if (dot < 0 || accepted.indexOf(name.slice(dot)) < 0) return attr(el, "data-msg-file_type");
      if (maxSize && files[i].size > maxSize) return attr(el, "data-msg-file_size");
    }
    return "";
  }

  // checkGroup validates radio/checkbox groups (fieldsets).
  function checkGroup(fieldset) {
    if (!fieldset.classList.contains("is-required")) return "";
    var checked = fieldset.querySelector("input:checked");
    return checked ? "" : attr(fieldset, "data-msg-required");
  }

  function checkWrapper(wrapper) {
    var text = "";
    if (wrapper.tagName === "FIELDSET") {
      text = checkGroup(wrapper);
    } else {
      var input = wrapper.querySelector("input,select,textarea");
      if (input) text = checkInput(input);
    }
    show(wrapper, text);
    return text === "";
  }

  function validate(form) {
    var first = null;
    form.querySelectorAll(".tonkago-form-field").forEach(function (wrapper) {
      if (!checkWrapper(wrapper) && !first) first = wrapper;
    });
    var alert = form.querySelector(".tonkago-form-alert");
    if (alert) {
      alert.textContent = first ? attr(form, "data-msg-summary") : "";
      alert.hidden = !first;
    }
    if (first) {
      var focus = first.querySelector("input,select,textarea");
      if (focus) focus.focus();
    }
    return !first;
  }

  function lock(form) {
    form.querySelectorAll("button[type=submit],input[type=submit]").forEach(function (button) {
      button.disabled = true;
      button.classList.add("is-busy");
    });
  }

  function unlock(form) {
    form.querySelectorAll("button[type=submit],input[type=submit]").forEach(function (button) {
      button.disabled = false;
      button.classList.remove("is-busy");
    });
  }

  // A message that appears while the pointer is down moves the page, and the
  // click misses its target. Such work waits until the click is done.
  var pressed = false;
  var waiting = [];
  function released() {
    setTimeout(function () {
      pressed = false;
      waiting.splice(0).forEach(function (work) { work(); });
    }, 0);
  }
  document.addEventListener("pointerdown", function () { pressed = true; }, true);
  document.addEventListener("pointerup", released, true);
  document.addEventListener("pointercancel", released, true);
  function afterPointer(work) {
    if (pressed) waiting.push(work);
    else work();
  }

  function submitNative(form) {
    HTMLFormElement.prototype.submit.call(form);
  }

  function setup(form) {
    if (form.__tonkagoForm) return;
    form.__tonkagoForm = true;
    form.noValidate = true;
    var touched = false;

    form.addEventListener("focusout", function (event) {
      var wrapper = event.target.closest && event.target.closest(".tonkago-form-field");
      if (!wrapper || (!touched && (event.target.value || "") === "")) return;
      afterPointer(function () { checkWrapper(wrapper); });
    });
    form.addEventListener("input", function (event) {
      var wrapper = event.target.closest && event.target.closest(".tonkago-form-field");
      if (wrapper && wrapper.classList.contains("is-invalid")) checkWrapper(wrapper);
    });
    form.addEventListener("change", function (event) {
      var wrapper = event.target.closest && event.target.closest(".tonkago-form-field");
      if (wrapper && (event.target.type === "file" || wrapper.classList.contains("is-invalid"))) checkWrapper(wrapper);
    });

    form.addEventListener("submit", function (event) {
      touched = true;
      if (attr(form, "data-preview") === "true") {
        event.preventDefault();
        return;
      }
      if (!validate(form)) {
        event.preventDefault();
        return;
      }
      var js = form.querySelector("input[name=_js]");
      if (js) js.value = attr(form, "data-js");
      lock(form);
      if (attr(form, "data-captcha") === "recaptcha-v3" && window.grecaptcha) {
        event.preventDefault();
        var key = attr(form, "data-captcha-key");
        var field = form.querySelector("input[name='" + attr(form, "data-captcha-field") + "']");
        // Without a token the server answers with the captcha message.
        var send = function (token) {
          if (field) field.value = token || "";
          submitNative(form);
        };
        window.grecaptcha.ready(function () {
          try {
            window.grecaptcha.execute(key, { action: attr(form, "data-captcha-action") }).then(send, function () { send(""); });
          } catch (_) {
            send(""); // a wrong key or action throws
          }
        });
      }
    });
  }

  function init() {
    document.querySelectorAll("form[data-tonkago-form]").forEach(setup);
  }

  // Back/forward cache: re-enable the button when the page returns.
  window.addEventListener("pageshow", function () {
    document.querySelectorAll("form[data-tonkago-form]").forEach(unlock);
  });

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
