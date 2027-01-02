"""With Chrome installed and the playground running, use
uv run --with playwright python tests/playground/editor.py http://127.0.0.1:8080
"""

import sys

from playwright.sync_api import expect, sync_playwright


def check_navigation(page, edit_again):
    page.goto(sys.argv[1])
    expect(page.locator("#status")).to_contain_text("Generated")
    page.locator("#auto").uncheck()
    page.locator("[data-id=config]").click()
    page.locator("#yaml").click()
    config = page.locator("#config")
    config.fill(config.input_value().replace("emit_interface: false", "emit_interface: yes"))
    page.locator("#visual").click()
    expect(page.locator("[name=emit_interface]")).to_be_checked()

    package = page.locator("[name=package]")
    package.fill("first")
    # Hold the first save until both tabs have been requested.
    page.evaluate("""() => {
        const send = window.fetch;
        const gate = Promise.withResolvers();
        window.release = gate.resolve;
        window.saves = 0;
        window.fetch = async (...args) => {
            if (args[0] === "/api/config" && ++window.saves === 1) await gate.promise;
            return send(...args);
        };
        window.firstTab = document.querySelector("[data-id=schema]").onclick();
    }""")
    if edit_again:
        package.fill("second")
    page.locator("[data-id=query]").click()
    if edit_again:
        expect(page.locator("#query")).to_be_visible()
    page.evaluate("() => { window.release(); return window.firstTab; }")
    expect(page.locator("#query")).to_be_visible()
    assert page.evaluate("window.saves") == (2 if edit_again else 1)
    assert ("package: second" if edit_again else "package: first") in config.input_value()


def check_invalid_draft(page):
    page.goto(sys.argv[1])
    expect(page.locator("#status")).to_contain_text("Generated")
    page.locator("[data-id=config]").click()
    out = page.locator("[name=out]")
    out.fill("")
    page.once("dialog", lambda dialog: dialog.dismiss())
    page.locator("#yaml").click()
    expect(out).to_have_value("")
    page.once("dialog", lambda dialog: dialog.accept())
    page.locator("#language").select_option("python")
    expect(page.locator("#settings legend")).to_have_text("Python")
    page.locator("#language").select_option("custom")
    expect(page.locator("#settings legend")).to_have_text("Go")
    expect(out).to_have_value("db")


def check_c_preset(page):
    page.goto(sys.argv[1])
    expect(page.locator("#status")).to_contain_text("Generated")
    page.locator("#language").select_option("c")
    expect(page.locator("#language option:checked")).to_have_text("C")
    expect(page.locator("#runtime option:checked")).to_have_text("unixODBC")
    expect(page.locator("#files")).to_have_text("db/queries.h")
    expect(page.locator("#code")).to_contain_text("sqlc_GetAuthor(")

    page.locator("[data-id=config]").click()
    expect(page.locator("#settings legend")).to_have_text("C")
    expect(page.locator("[name=runtime]")).to_have_value("odbc")
    out = page.locator("[name=out]")
    out.fill("include")
    expect(page.locator("#files")).to_have_text("include/queries.h")
    page.locator("#yaml").click()
    config = page.locator("#config")
    config.fill(config.input_value().replace("out: include", "out: headers"))
    expect(page.locator("#files")).to_have_text("headers/queries.h")
    page.locator("#visual").click()
    expect(out).to_have_value("headers")


with sync_playwright() as playwright:
    browser = playwright.chromium.launch(channel="chrome")
    page = browser.new_page()
    check_navigation(page, edit_again=False)
    check_navigation(page, edit_again=True)
    check_invalid_draft(page)
    check_c_preset(page)
    browser.close()
