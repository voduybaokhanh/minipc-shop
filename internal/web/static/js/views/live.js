import { h } from "../dom.js";
import { createLivePanel } from "../components/livepanel.js";
import { createScenarios } from "../components/scenarios.js";
import { sagaFlow } from "../components/sagaflow.js";

export const liveView = {
  mount(container) {
    const panel = createLivePanel();
    const scenarios = createScenarios();

    container.append(
      h(
        "div",
        { class: "container page" },
        h(
          "header",
          { class: "page__head" },
          h("p", { class: "eyebrow", text: "Observability" }),
          h("h1", { text: "Live system" }),
          h("p", {
            class: "page__lede",
            text: "Every event the services publish, as it happens. Trigger a scenario and watch the lanes light up.",
          }),
        ),
        h(
          "section",
          { "aria-labelledby": "scn-title" },
          h("h2", {
            id: "scn-title",
            class: "section-title",
            text: "Try a scenario",
          }),
          scenarios.el,
        ),
        h(
          "div",
          { class: "live-layout" },
          panel.el,
          h(
            "details",
            { class: "explainer", open: true },
            h("summary", { text: "How to read this" }),
            h("p", {
              text: "Each order is a saga: services react to each other's events instead of calling one another directly. Dots on the swimlane are events, placed in the lane of the service that emitted them.",
            }),
            h(
              "ul",
              { class: "legend" },
              h(
                "li",
                null,
                h("span", {
                  class: "legend__dot legend__dot--ok",
                  "aria-hidden": "true",
                  text: "✓",
                }),
                " success",
              ),
              h(
                "li",
                null,
                h("span", {
                  class: "legend__dot legend__dot--fail",
                  "aria-hidden": "true",
                  text: "✕",
                }),
                " failure",
              ),
              h(
                "li",
                null,
                h("span", {
                  class: "legend__dot legend__dot--info",
                  "aria-hidden": "true",
                  text: "+",
                }),
                " order started",
              ),
            ),
            sagaFlow(),
          ),
        ),
      ),
    );

    return { title: "Live system", destroy: () => panel.destroy() };
  },
};
