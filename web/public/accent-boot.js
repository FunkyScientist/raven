// Applies the saved accent before the app renders so there's no flash of the default colour.
try {
  var v = JSON.parse(localStorage.getItem("raven.accentVars") || "null");
  if (v) for (var k in v) document.documentElement.style.setProperty(k, v[k]);
} catch (e) {}
