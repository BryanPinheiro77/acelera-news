"use server";

import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import { accountOrigin } from "@/lib/account-origin";
import { accountAPI } from "@/lib/account-api";
import * as flow from "@/lib/account-flow";
import type { Result } from "@/lib/account-flow";

async function request(): Promise<flow.AccountRequest> {
  return { headers: await headers(), origin: accountOrigin(), cookies: await cookies(), api: accountAPI };
}

export async function registerAccount(_previous: Result, data: FormData): Promise<Result> {
  return flow.register(await request(), data);
}

export async function verifyAccount(_previous: Result, data: FormData): Promise<Result> {
  return flow.verify(await request(), data);
}

export async function loginAccount(_previous: Result, data: FormData): Promise<Result> {
  const result = await flow.login(await request(), data);
  if (result) return result;
  redirect("/account");
}

export async function requestPasswordReset(_previous: Result, data: FormData): Promise<Result> {
  return flow.requestReset(await request(), data);
}

export async function resetPassword(_previous: Result, data: FormData): Promise<Result> {
  return flow.reset(await request(), data);
}

export async function changePassword(_previous: Result, data: FormData): Promise<Result> {
  return flow.changePassword(await request(), data);
}

export async function logoutAccount(): Promise<Result> {
  const result = await flow.logout(await request());
  if (result) return result;
  redirect("/account");
}

export async function deleteAccount(_previous: Result, data: FormData): Promise<Result> {
  const result = await flow.deleteAccount(await request(), data);
  if (result) return result;
  redirect("/account");
}

export async function refreshAccountSession() {
  await flow.refresh(await request());
}
