#!/usr/bin/env python3
"""Render a controller guest SSH policy. This tool never applies firewall rules."""

import argparse
import ipaddress


def render(operator_sources):
    networks = [ipaddress.ip_network(source, strict=True) for source in operator_sources]
    permitted = tuple(map(ipaddress.ip_network, (
        "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "fc00::/7",
    )))
    if not networks or any(not any(net.version == block.version and net.subnet_of(block)
                                  for block in permitted) for net in networks):
        raise ValueError("use explicit private, ULA, or mesh management source CIDRs")
    ipv4 = [str(net) for net in ipaddress.collapse_addresses(n for n in networks if n.version == 4)]
    ipv6 = [str(net) for net in ipaddress.collapse_addresses(n for n in networks if n.version == 6)]
    lines = [
        "table inet oikela_controller_ssh {",
        "    chain input {",
        "        type filter hook input priority filter; policy accept;",
        "        ct state established,related accept",
        '        iifname "lo" tcp dport 22 accept',
    ]
    for family, sources in (("ip", ipv4), ("ip6", ipv6)):
        if sources:
            lines.append(f"        {family} saddr {{ {', '.join(sources)} }} tcp dport 22 accept")
    lines.extend(("        tcp dport 22 counter drop", "    }", "}"))
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--management-source", action="append", required=True,
                        help="Repeat for every reviewed management source CIDR, including required dev access.")
    args = parser.parse_args()
    try:
        print(render(args.management_source), end="")
    except ValueError as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
