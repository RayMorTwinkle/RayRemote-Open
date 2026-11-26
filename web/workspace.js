// The canvas owns the document. Remote input changes just this model and does
// not dispatch synthetic OS or browser input to another window.
function whiteboard(canvas, summary) {
    const ctx = canvas.getContext("2d");
    const pins = [];
    let note = "";
    function draw() {
        ctx.fillStyle = "#172a25";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        ctx.fillStyle = "#4e6b60";
        for (let x = 20; x < 960; x += 32) {
            for (let y = 18; y < 540; y += 32) ctx.fillRect(x, y, 2, 2);
        }
        ctx.fillStyle = "#e1ebce";
        ctx.font = "600 37px system-ui";
        ctx.fillText("Session whiteboard", 42, 69);
        ctx.font = "21px system-ui";
        ctx.fillText("Click the shared picture to place a pin.", 43, 110);
        ctx.fillStyle = "#c8f791";
        pins.forEach(({x, y}, i) => {
            ctx.beginPath();
            ctx.arc(x * 960, y * 540, 13, 0, 2 * Math.PI);
            ctx.fill();
            ctx.font = "600 16px system-ui";
            ctx.fillText(String(i + 1), Math.min(915, x * 960 + 18), Math.max(20, y * 540));
        });
        ctx.fillStyle = "#e1ebce";
        ctx.font = "24px system-ui";
        if (note) {
            ctx.fillStyle = "#243b30";
            ctx.fillRect(22, 468, 916, 58);
            ctx.fillStyle = "#e1ebce";
            ctx.fillText(note, 42, 506, 865);
        }
        summary.textContent = pins.length + " pins" + (note ? " · " + note : "");
    }
    function apply(m) {
        if (m.type === "pin" && [m.x,m.y].every(n => Number.isFinite(n) && n >= 0 && n <= 1)) {
            if (pins.length >= 64) pins.shift();
            pins.push({x:m.x,y:m.y});
        } else if (m.type === "note" && typeof m.text === "string") {
            note = m.text.slice(0,72);
        } else return;
        draw();
    }
    function reset() { pins.length = 0; note = ""; draw(); }
    reset();
    return { apply, reset, draw };
}
