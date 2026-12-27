'use strict';
// Shows why the login did not work.
const why = document.getElementById(location.search.slice(1));
if (why?.classList.contains('issue')) { why.style.display = 'block'; why.setAttribute('role', 'alert'); const box = document.getElementById('password'); box.setAttribute('aria-describedby', why.id); box.setAttribute('aria-invalid', 'true'); }
