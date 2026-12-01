// AI advisor: floating button + chat panel. Sends the last 10 messages as history.
import { h } from "../dom.js";
import { chat, describeError } from "../api.js";
import { money } from "../format.js";
import { addToCart } from "../store.js";
import { icon } from "./icons.js";
import { toast } from "./toast.js";

const HISTORY_LIMIT = 10;
const SUGGESTIONS = [
  "Quiet mini PC for office work",
  "Best value for light gaming",
  "Something with lots of storage",
];

export function initAdvisor(root) {
  const messages = []; // { role: 'user' | 'assistant', content }
  let busy = false;
  let offline = false;
  let lastUserText = null;

  const fab = h(
    "button",
    {
      class: "advisor-fab btn btn--primary",
      type: "button",
      "aria-expanded": "false",
      "aria-controls": "advisor-panel",
      on: { click: () => toggle() },
    },
    icon("sparkle", 18),
    h("span", { class: "advisor-fab__label", text: "Ask the AI advisor" }),
  );
  const log = h("div", {
    class: "advisor__log",
    role: "log",
    "aria-live": "polite",
    tabindex: "0",
    "aria-label": "Conversation",
  });
  const typing = h(
    "div",
    {
      class: "advisor__typing",
      hidden: true,
      "aria-label": "Advisor is typing",
    },
    h("span"),
    h("span"),
    h("span"),
  );
  const input = h("textarea", {
    class: "input",
    id: "advisor-input",
    rows: 1,
    maxlength: 500,
    placeholder: "What do you need it for?",
    on: {
      keydown: (e) => {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          form.requestSubmit();
        }
      },
    },
  });
  const sendBtn = h(
    "button",
    {
      class: "btn btn--primary btn--icon",
      type: "submit",
      "aria-label": "Send message",
    },
    icon("send", 18),
  );
  const offlineBox = h(
    "div",
    {
      class: "notice notice--info advisor__offline",
      hidden: true,
      role: "status",
    },
    "AI advisor is offline (no API key configured on this deployment). The rest of the shop works as normal.",
  );
  const form = h(
    "form",
    {
      class: "advisor__form",
      on: {
        submit: (e) => {
          e.preventDefault();
          send(input.value);
        },
      },
    },
    h("label", {
      class: "sr-only",
      for: "advisor-input",
      text: "Message to the AI advisor",
    }),
    input,
    sendBtn,
  );

  const panel = h(
    "section",
    {
      class: "advisor",
      id: "advisor-panel",
      role: "dialog",
      "aria-labelledby": "advisor-title",
      inert: true,
      on: {
        keydown: (e) => {
          if (e.key === "Escape") toggle(false);
        },
      },
    },
    h(
      "div",
      { class: "advisor__head" },
      h("h2", { id: "advisor-title", text: "AI advisor" }),
      h(
        "button",
        {
          class: "btn btn--ghost btn--icon",
          type: "button",
          "aria-label": "Close AI advisor",
          on: { click: () => toggle(false) },
        },
        icon("close"),
      ),
    ),
    log,
    typing,
    offlineBox,
    form,
  );
  root.append(fab, panel);

  function toggle(next = panel.inert) {
    panel.inert = !next;
    panel.classList.toggle("is-open", next);
    fab.setAttribute("aria-expanded", String(next));
    if (next) {
      if (!log.children.length) welcome();
      input.focus();
    } else {
      fab.focus();
    }
  }

  function bubble(role, text, extra) {
    const b = h(
      "div",
      { class: `msg msg--${role}` },
      h("p", { class: "msg__text", text }),
      extra,
    );
    log.append(b);
    log.scrollTop = log.scrollHeight;
    return b;
  }

  function welcome() {
    bubble(
      "assistant",
      "Hi! Tell me what you will use the mini PC for and I will recommend a few from the catalog.",
      h(
        "div",
        { class: "msg__suggest" },
        SUGGESTIONS.map((s) =>
          h(
            "button",
            {
              class: "chip chip--btn",
              type: "button",
              on: { click: () => send(s) },
            },
            s,
          ),
        ),
      ),
    );
  }

  function productCards(products) {
    return h(
      "ul",
      { class: "msg__products" },
      products.map((p) =>
        h(
          "li",
          { class: "rec" },
          h(
            "div",
            null,
            h("p", { class: "rec__name", text: p.name }),
            h("p", { class: "rec__price mono", text: money(p.priceCents) }),
          ),
          h(
            "button",
            {
              class: "btn btn--sm",
              type: "button",
              "aria-label": `Add ${p.name} to cart`,
              on: {
                click: () => {
                  addToCart(p.id, 1);
                  toast(`Added ${p.name}`);
                },
              },
            },
            icon("plus", 14),
            "Add",
          ),
        ),
      ),
    );
  }

  function setBusy(on) {
    busy = on;
    typing.hidden = !on;
    sendBtn.disabled = on || offline;
    input.disabled = offline;
    if (on) log.scrollTop = log.scrollHeight;
  }

  async function send(text) {
    const message = text.trim();
    if (!message || busy || offline) return;
    input.value = "";
    lastUserText = message;
    bubble("user", message);
    setBusy(true);
    try {
      const history = messages.slice(-HISTORY_LIMIT);
      const data = await chat(message, history);
      messages.push(
        { role: "user", content: message },
        { role: "assistant", content: data.reply },
      );
      messages.splice(0, Math.max(0, messages.length - HISTORY_LIMIT));
      bubble(
        "assistant",
        data.reply,
        data.products?.length ? productCards(data.products) : null,
      );
    } catch (err) {
      if (err.code === "llm_not_configured") {
        offline = true;
        offlineBox.hidden = false;
        form.hidden = true;
      } else {
        const hint =
          err.status === 502
            ? "The advisor could not reach its language model. Try again in a few seconds."
            : describeError(err);
        bubble(
          "error",
          hint,
          h(
            "button",
            {
              class: "btn btn--sm",
              type: "button",
              on: { click: () => send(lastUserText) },
            },
            icon("refresh", 14),
            "Retry",
          ),
        );
      }
    } finally {
      setBusy(false);
    }
  }
}
