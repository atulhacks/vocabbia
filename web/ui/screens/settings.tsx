"use client";
import { type Account, Photo, Themes, View } from "../studio";

export function Settings({ account }: { account: Account }) {
  return (
    <View title="Settings">
      <div className="work">
        <div className="col thin">
          <section className="grid gap-3">
            <h2>Profile</h2>
            <div className="sheet-box">
              <div className="flex items-center gap-4">
                <Photo account={account} />
                <div className="min-w-0">
                  <h3 className="clip">{account.name}</h3>
                  <p className="lead">
                    {account.detail === "Telegram"
                      ? "Your name and photo come from Telegram, and update when you sign in."
                      : account.detail}
                  </p>
                </div>
              </div>
            </div>
          </section>
          <section className="grid gap-3">
            <h2>Appearance</h2>
            <div className="sheet-box">
              <div className="set">
                <p className="lead">System follows your device.</p>
                <Themes theme={account.theme} />
              </div>
            </div>
          </section>
          <section className="grid gap-3">
            <h2>This device</h2>
            <div className="sheet-box">
              <form action="/sign-out" method="post" className="set">
                <p className="lead">
                  Signing out also clears the script you were writing in this browser.
                </p>
                <button type="submit" className="btn ghost">
                  Sign out
                </button>
              </form>
            </div>
          </section>
        </div>
      </div>
    </View>
  );
}
