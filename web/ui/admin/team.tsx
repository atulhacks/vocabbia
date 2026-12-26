"use client";
import Link from "next/link";
import { type Teammate, useLook } from "@/lib/admin";
import { type Page, say } from "@/lib/api";
import { Trouble } from "../parts";
import { View } from "../studio";
import { useOffice } from "./frame";
import { CustomerLink, Grid, Tag, Waiting } from "./parts";

export function Team() {
  const { boss } = useOffice();
  const { data, error } = useLook<Page<Teammate>>("/team");
  return (
    <View title="Team">
      <div className="work">
        <div className="col">
          <p className="lead">
            Admins can change everything. Support can look at everything, and change nothing.
          </p>
          <Trouble>{error && say(error)}</Trouble>
          {!data && !error && <Waiting rows={3} />}
          {data && (
            <Grid name="Team" heads={["Name", "Role"]}>
              {data.items.map((t) => (
                <tr key={t.id}>
                  <th scope="row">
                    <CustomerLink id={t.id} name={t.name} />
                    <small className="clip">{t.email}</small>
                  </th>
                  <td data-label="Role">
                    <Tag tone={t.role === "admin" ? "warm" : "calm"}>
                      {t.role === "admin" ? "Admin" : "Support"}
                    </Tag>
                  </td>
                </tr>
              ))}
            </Grid>
          )}
          {boss && (
            <p className="hint">
              To add someone, ask them to sign in on the website once. Then{" "}
              <Link href="/admin/customers" className="underline">
                find them under Customers
              </Link>{" "}
              and choose More, Change team role.
            </p>
          )}
        </div>
      </div>
    </View>
  );
}
