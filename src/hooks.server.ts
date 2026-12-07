// Imported first, so console is routed through the logger before anything else logs.
import { logger } from "$lib/server/logger";

import "temporal-polyfill/global";
import { env } from "$env/dynamic/private";
import { env as envPublic } from "$env/dynamic/public";
import { createMember } from "$lib/utils/member";
import { themes, type Theme } from "$lib/utils/themes";
import {
  cookieName,
  defineCustomServerStrategy,
  getLocale,
} from "$paraglide/runtime";
import authorizedPrismaClient from "$lib/server/authorizedPrisma";
import Authentik, {
  type AuthentikProfile,
} from "@auth/core/providers/authentik";
import { SvelteKitAuth } from "@auth/sveltekit";
import {
  isTokenValid,
  fetchNewToken,
  decodeAccessToken,
} from "$lib/utils/auth";
import {
  isRedirect,
  redirect,
  type Handle,
  type HandleServerError,
} from "@sveltejs/kit";
import { sequence } from "@sveltejs/kit/hooks";
import { enhance } from "@zenstackhq/runtime";
import { randomBytes } from "crypto";
import { getAccessPolicies } from "./hooks.server.helpers";
import { getDerivedRoles } from "$lib/utils/authorization";
import { PrismaClientValidationError } from "@prisma/client/runtime/library";
import { getExtendedPrismaClient } from "$lib/server/extendedPrisma";
import { paraglideMiddleware } from "$paraglide/server";
import { getRequestEvent } from "$app/server";
import {
  httpRequestsTotal,
  httpRequestDurationMs,
  inflightRequests,
} from "$lib/server/metrics";

const { handle: authHandle } = SvelteKitAuth({
  secret: env.AUTH_SECRET,
  trustHost: true,
  providers: [
    Authentik({
      clientId: env.AUTH_AUTHENTIK_CLIENT_ID,
      clientSecret: env.AUTH_AUTHENTIK_CLIENT_SECRET,
      issuer: envPublic.PUBLIC_AUTH_AUTHENTIK_ISSUER,
      profile: (profile: AuthentikProfile) => {
        return {
          id: profile.sub,
          given_name: profile.given_name,
          family_name: profile.family_name,
          email: profile.email,
          student_id: profile.preferred_username,
          group_list: profile.groups,
        };
      },
      authorization: {
        params: { scope: "openid profile email offline_access splitname" },
      },
    }),
  ],
  callbacks: {
    async jwt({ token, user, account }) {
      if (user) {
        token.student_id = user.student_id;
        token.group_list = user.group_list ?? [];
        token.given_name = user.given_name;
        token.family_name = user.family_name;
        token.email = user.email;
      }

      if (account) {
        token.refresh_token = account.refresh_token;
        token.id_token = account.id_token;
        token.expires_at = account.expires_at;
        return token;
      }

      if (isTokenValid(token)) {
        return token;
      }

      try {
        const newToken = await fetchNewToken(token, {
          clientId: env.AUTH_AUTHENTIK_CLIENT_ID,
          clientSecret: env.AUTH_AUTHENTIK_CLIENT_SECRET,
          tokenEndpoint: envPublic.PUBLIC_AUTH_AUTHENTIK_TOKEN_ENDPOINT,
        });

        const accessToken = newToken.access_token as string;
        const decodedToken = decodeAccessToken(accessToken);

        token.access_token = accessToken;
        token.group_list = (decodedToken["groups"] as string[]) ?? [];
        token.id_token = newToken.id_token;
        token.expires_at = Math.floor(Date.now() / 1000) + newToken.expires_in;
        token.refresh_token = newToken.refresh_token ?? token.refresh_token;
        delete token.error;

        return token;
      } catch (error) {
        console.error("Error refreshing Authentik access_token:", error);
        token.error = "RefreshTokenError";

        return token;
      }
    },
    session({ session, token }) {
      if (token) {
        if (session?.user) {
          session.user.student_id = token.student_id;
          session.user.email = token.email ?? "";
          session.user.group_list = token.group_list;
          session.user.given_name = token.given_name;
          session.user.family_name = token.family_name;
        }

        session.error = token.error;
        if (session.error) {
          throw redirect(302, "/signout");
        }
      }

      return session;
    },
    /**
     * Controls which URLs are allowed for redirection after authentication.
     * - Allows relative callback URLs for internal navigation.
     * - Only permits absolute URLs if their hostname matches trusted domains (e.g., localhost, dsek.se).
     *   This prevents open redirect vulnerabilities by restricting redirects to known safe domains.
     */
    redirect({ url, baseUrl }) {
      // Handle relative callback URLs
      if (url.startsWith("/")) return `${baseUrl}${url}`;

      // Handle callback URLs to trusted domains
      const hostname = new URL(url).hostname;
      const allowedHostnames = ["localhost", "dsek.se"];
      const isAllowed = allowedHostnames.some(
        (h) => hostname === h || hostname.endsWith(`.${h}`),
      );
      if (isAllowed) return url;

      return baseUrl;
    },
  },
});

const databaseHandle: Handle = async ({ event, resolve }) => {
  const session = await event.locals.auth();

  if (!session?.user) {
    const prisma = getExtendedPrismaClient(
      getLocale(),
      session?.user.student_id,
    );
    let externalCode = event.cookies.get("externalCode"); // Retrieve the externalCode from cookies
    if (!externalCode) {
      // Generate a new externalCode if it doesn't exist
      externalCode = randomBytes(16).toString("hex");
      event.cookies.set("externalCode", externalCode, {
        httpOnly: false, // Make the cookie accessible to client-side JavaScript
        path: "/", // Cookie is available on all pages
        secure: process.env["NODE_ENV"] === "production", // Only send cookie over HTTPS in production
      });
    }
    const roles = getDerivedRoles(undefined, false);
    const policies = await getAccessPolicies(prisma, roles);
    const user = {
      studentId: undefined,
      memberId: undefined,
      policies,
      externalCode: externalCode, // For anonymous users
      roles,
    };
    event.locals.prisma = enhance(prisma, {
      user,
    });
    event.locals.user = user;
  } else {
    const existingMember = await authorizedPrismaClient.member.findUnique({
      where: { studentId: session.user.student_id },
    });

    const prisma = getExtendedPrismaClient(
      getLocale(),
      session?.user.student_id,
    );
    const member =
      existingMember ||
      (await createMember(prisma, {
        studentId: session.user.student_id,
        firstName: session.user.given_name,
        lastName: session.user.family_name,
        email: session.user.email,
      }));

    if (
      event.url.pathname != "/onboarding" &&
      (!member.classProgramme || !member.classYear) // consider adding email here, but make sure to fix onboarding as well
    ) {
      redirect(302, "/onboarding");
    }

    const roles = getDerivedRoles(
      session.user.group_list,
      !!session.user.student_id,
      member.classYear ?? undefined,
      member.classProgramme ?? undefined,
    );
    const user = {
      studentId: session.user.student_id,
      memberId: member!.id,
      policies: await getAccessPolicies(prisma, roles, session.user.student_id),
      roles,
    };

    event.locals.prisma = enhance(prisma, { user });
    event.locals.user = user;
    event.locals.member = member!;
  }

  return resolve(event);
};

const APP_INSETS_REGEX = /APP-INSETS\s*\(([^)]*)\)/;
const appHandle: Handle = async ({ event, resolve }) => {
  const userAgent = event.request.headers.get("user-agent");
  if (userAgent?.startsWith("DSEK-APP") || env.MOCK_IS_APP === "true") {
    event.locals.isApp = true;
    const insetsJson = APP_INSETS_REGEX.exec(userAgent ?? "")?.[1];
    const insets = JSON.parse(insetsJson ?? "{}");
    event.locals.appInfo = {
      os: userAgent?.substring(10).split(")")[0] ?? undefined,
      insets: {
        top: insets?.top ? Number(insets.top) : 0,
        bottom: insets?.bottom ? Number(insets.bottom) : 0,
        left: insets?.left ? Number(insets.left) : 0,
        right: insets?.right ? Number(insets.right) : 0,
      },
    };
  } else {
    event.locals.isApp = false;
    event.locals.appInfo = undefined;
  }
  return resolve(event);
};

const themeHandle: Handle = async ({ event, resolve }) => {
  let theme = event.cookies.get("theme");

  if (!theme || !themes.includes(theme as Theme)) {
    theme = "dark";
  }
  // get theme from cookies and send to frontend to show correct icon in theme switch
  event.locals.theme = theme as Theme;

  return resolve(event, {
    transformPageChunk: ({ html }) => {
      return html.replace("%theme%", theme);
    },
  });
};

// Prisma error messages can include personal data, so we just summarize them.
function summarizePrismaValidationError(error: PrismaClientValidationError) {
  const [query] = error.message.trim().split("\n");
  const stackFrames = (error.stack ?? "")
    .split("\n")
    // ZenStack joins the frames with commas.
    .map((line) => line.trim().replace(/,$/, ""))
    .filter((line) => line.startsWith("at "));
  return { message: query, stack: stackFrames.join("\n") };
}

export const handleError: HandleServerError = ({
  error,
  event,
  status,
  message,
}) => {
  // Client errors are logged by requestLogHandle along with every other request.
  if (status < 500) {
    return { message };
  }

  // Only the path is logged, since the query string can hold tokens or personal data.
  const request = {
    method: event.request.method,
    path: event.url.pathname,
    route: event.route.id ?? "unmatched",
  };

  if (error instanceof PrismaClientValidationError) {
    logger.error(
      { ...request, error: summarizePrismaValidationError(error) },
      "Prisma validation error",
    );
  } else {
    logger.error({ ...request, error }, "Unexpected error");
  }

  return { message };
};

// Logs one line per request.
const requestLogHandle: Handle = async ({ event, resolve }) => {
  if (env.REQUEST_LOGGING !== "true") {
    return resolve(event);
  }

  const start = performance.now();
  let status = 500;

  try {
    const response = await resolve(event);
    status = response.status;
    return response;
  } catch (error) {
    // Redirects thrown by later hooks, such as the one to /onboarding, end up here.
    if (isRedirect(error)) {
      status = error.status;
    }
    throw error;
  } finally {
    const end = performance.now();

    const fields = {
      method: event.request.method,
      // Only the path is logged, since the query string can hold tokens or personal data.
      path: event.url.pathname,
      route: event.route.id ?? "unmatched",
      status,
      durationMilliseconds: Math.round(end - start),
      memberId: event.locals.user?.memberId,
      userAgent: event.request.headers.get("user-agent"),
    };

    if (status >= 500) {
      logger.error(fields, "request");
    } else {
      logger.info(fields, "request");
    }
  }
};

const paraglideHandle: Handle = ({ event, resolve }) =>
  paraglideMiddleware(
    event.request,
    async ({ request: localizedRequest, locale }) => {
      event.request = localizedRequest;

      try {
        const session = await event.locals.auth?.();
        const existing = event.cookies.get(cookieName);

        // If the server-determined locale exists (from your custom-server strategy)
        // and the user is logged in, set the cookie if it is missing or different.
        if (session?.user && locale && existing !== locale) {
          console.log("hook", locale);
          event.cookies.set(cookieName, locale, {
            path: "/",
            httpOnly: false, // client JS must read it
            sameSite: "lax",
            maxAge: 60 * 60 * 24 * 365, // 1 year
          });
        }
      } catch (err) {
        // don't fail the whole request if cookie write or auth check fails
        console.error("paraglide: failed to set locale cookie", err);
      }
      return resolve(event, {
        transformPageChunk: ({ html }) => {
          return html.replace(
            "%lang%",
            (event.locals.member?.language as "sv" | "en") ?? locale,
          );
        },
      });
    },
  );

defineCustomServerStrategy("custom-userPreference", {
  getLocale: async () => {
    const data = getRequestEvent();
    const studentId = (await data.locals.auth())?.user.student_id;
    if (studentId) {
      const lang = await authorizedPrismaClient.member.findFirst({
        where: { studentId },
        select: { language: true },
      });
      return lang?.language ?? undefined;
    }
    return undefined;
  },
});

export const handle = sequence(
  async ({ event, resolve }) => {
    const route = event.route.id ?? "unmatched";
    const method = event.request.method;

    inflightRequests.inc();
    const endTimer = httpRequestDurationMs.startTimer({ method, route });
    try {
      const response = await resolve(event);
      const status = String(response.status);
      httpRequestsTotal.inc({ method, route, status_code: status });
      endTimer({ status_code: status });
      return response;
    } finally {
      inflightRequests.dec();
    }
  },
  requestLogHandle,
  authHandle,
  paraglideHandle,
  databaseHandle,
  appHandle,
  themeHandle,
);
