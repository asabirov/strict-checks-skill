#!/usr/bin/env python3
# -*- coding: utf-8 -*-

# Copyright 2026 Example Authors
# SPDX-License-Identifier: Apache-2.0

# Why: the payment provider refuses more than 100 items in one request.
"""Limits of the payment provider."""

from __future__ import annotations


def batch(items):
    # type: (list[str]) -> list[list[str]]
    # noqa: C901
    return [items]


@click.command
def run():
    """Run the batch job."""
    return batch([])


def reason():
    """Why: the provider needs the id."""
    return 1


def help_text():
    text = """
# not a comment
"""
    print(__doc__)
    return text


# /// script
# requires-python = ">=3.11"
# ///
