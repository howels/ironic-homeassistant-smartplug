"""Check the Ironic Redfish blueprint contract without a Home Assistant core."""

from pathlib import Path
import re
import sys

import yaml

ROOT = Path(__file__).resolve().parents[1]
BLUEPRINT = ROOT / "blueprints" / "ironic_redfish_smart_plug.yaml"


class Loader(yaml.SafeLoader):
    pass


def _tagged(loader, suffix, node):
    if isinstance(node, yaml.ScalarNode):
        return loader.construct_scalar(node)
    if isinstance(node, yaml.SequenceNode):
        return loader.construct_sequence(node)
    return loader.construct_mapping(node)


Loader.add_multi_constructor("!", _tagged)


def main() -> int:
    text = BLUEPRINT.read_text()
    lan = "." + "lan"
    person = "how" + "ell"
    for pattern in (re.escape(lan) + r"\b", r"\b" + person + r"\b", r"\d+\.\d+\.\d+\.\d+"):
        if re.search(pattern, text):
            print(f"blueprint contains forbidden pattern {pattern}", file=sys.stderr)
            return 1
    if "/set" in text:
        print("blueprint publishes the switch command topic", file=sys.stderr)
        return 1
    if "mqtt.publish" not in text or "plug_state_topic" not in text:
        print("blueprint does not publish the mains sensor", file=sys.stderr)
        return 1

    doc = yaml.load(text, Loader)
    bp = doc["blueprint"]
    if bp["author"] != "howels":
        print("author", bp["author"], file=sys.stderr)
        return 1
    if bp["domain"] != "automation":
        print("domain", file=sys.stderr)
        return 1
    if not bp["source_url"].endswith("home-assistant/blueprints/ironic_redfish_smart_plug.yaml"):
        print("source_url", bp["source_url"], file=sys.stderr)
        return 1

    device = bp["input"]["redfish_device"]["selector"]["device"]
    if device["integration"] != "mqtt" or device["manufacturer"] != "ironic-redfish-proxy" or device["model"] != "ironic-redfish-proxy":
        print("device selector", device, file=sys.stderr)
        return 1
    device_entity = device["entity"]
    if device_entity.get("domain") != "switch":
        print("device entity filter", device_entity, file=sys.stderr)
        return 1
    plug = bp["input"]["power_plug"]["selector"]["entity"]
    if plug["domain"] != "switch" or plug["device_class"] != "outlet":
        print("plug selector", plug, file=sys.stderr)
        return 1
    if bp["input"]["debounce_seconds"]["default"] != 1:
        print("debounce default", file=sys.stderr)
        return 1
    if bp["input"]["minimum_off_seconds"]["default"] != 5:
        print("minimum off default", file=sys.stderr)
        return 1
    if doc["mode"] != "parallel":
        print("mode", doc["mode"], file=sys.stderr)
        return 1

    rendered = yaml.dump(doc)
    for needle in ("switch.turn_on", "switch.turn_off", "ironic-redfish-proxy:", "cycle off"):
        if needle not in text:
            print(f"missing {needle}", file=sys.stderr)
            return 1
    if "turned_on" not in rendered and "turned_on" not in text:
        print("missing device trigger", file=sys.stderr)
        return 1
    print("ok", BLUEPRINT)
    return 0


if __name__ == "__main__":
    sys.exit(main())
