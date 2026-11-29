// The Formats page: web/formats.json, which cli/matrix_test.go makes, as
// a table, its formats ranked by score (best first) as the JSON has them.
(async () => {
	const $ = (id) => document.getElementById(id);
	const marks = { survives: "✓", degrades: "~", lost: "✗" };
	const words = { survives: "survives", degrades: "degrades", lost: "is lost" };
	// a note's `code` as code, the rest as text
	const note = (el, text) => {
		text.split("`").forEach((part, i) => {
			if (i % 2) {
				const c = document.createElement("code");
				c.textContent = part;
				el.append(c);
			} else {
				el.append(part);
			}
		});
	};
	let m;
	try {
		const res = await fetch("formats.json");
		if (!res.ok) throw new Error(res.status + " " + res.statusText);
		m = await res.json();
	} catch (e) {
		$("matrix").querySelector("caption").textContent = "The table could not be loaded: " + e.message;
		return;
	}
	const table = $("matrix");
	table.replaceChildren();
	const head = table.createTHead().insertRow();
	$("scoring").textContent = m.scoring;
	note($("bundle-note"), "* " + m.bundleNote); // a bundle's asterisk
	// a score as a bar and its percentage
	const scoreCell = (tr, sc) => {
		const cell = tr.insertCell();
		cell.className = "score";
		cell.title = sc.points + " of " + sc.of + " features (survives 1, degrades ½, is lost 0)";
		const bar = document.createElement("span");
		bar.className = "bar";
		const fill = document.createElement("span");
		fill.style.width = sc.percent + "%";
		bar.append(fill);
		cell.append(bar, " " + sc.percent + "%");
	};
	for (const h of ["Format", "Score", "Read", "Write", ...m.features.map((f) => f.name)]) {
		const th = document.createElement("th");
		th.scope = "col";
		th.textContent = h;
		head.append(th);
	}
	const body = table.createTBody();
	const notes = [];
	const only = [];
	for (const f of m.formats) {
		if (!f.features) {
			only.push(f.needs ? f.name + " (" + f.needs + ")" : f.name);
			continue;
		}
		const row = (name, cells, sc) => {
			const tr = body.insertRow();
			const th = document.createElement("th");
			th.scope = "row";
			th.textContent = name;
			tr.append(th);
			scoreCell(tr, sc);
			for (const yes of [f.read, f.write]) tr.insertCell().textContent = yes ? "✓" : "✗";
			for (const ft of m.features) {
				const cell = tr.insertCell();
				const c = cells[ft.key];
				if (!c) continue;
				cell.className = c.status;
				cell.textContent = marks[c.status];
				cell.title = ft.name + " " + words[c.status] + (c.note ? ": " + c.note.replaceAll("`", "") : "");
				if (c.note) {
					let i = notes.indexOf(c.note);
					if (i < 0) i = notes.push(c.note) - 1;
					const sup = document.createElement("sup");
					sup.textContent = i + 1;
					cell.append(sup);
				}
			}
		};
		// a format with modes: a row each, roundtrip (Fountain's markers
		// where it has no place) and clean (only what it shows as its own)
		if (f.clean) {
			row(f.name + ", roundtrip", f.features, f.score);
			row(f.name + ", clean", f.clean, f.cleanScore);
		} else {
			// a bundle (Fountain inside a container) with its asterisk
			row(f.bundle ? f.name + "*" : f.name, f.features, f.score);
		}
	}
	for (const n of notes) note($("notes").appendChild(document.createElement("li")), n);
	$("only").textContent = only.join(", ") + ".";
})();
