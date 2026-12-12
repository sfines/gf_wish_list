import { useState, useEffect } from 'react';
import { AuthForm } from './components/AuthForm';
import { WishlistDashboard } from './components/WishlistDashboard';
import { WishlistView } from './components/WishlistView';
import { ResetPassword } from './components/ResetPassword';
import { createClient } from './utils/supabase-client';
import { ApiError, getSharedWishlist } from './utils/api';
import { Button } from './components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './components/ui/card';
import { Toaster } from './components/ui/sonner';
import { toast } from 'sonner';
import { Session } from "@supabase/supabase-js";

const supabase = createClient();

const App = () => {
  const [session, setSession] = useState<Session | null>(null);
  // A share link is read from the URL on the very first render. A visitor who
  // opens one has no account, so there must never be a moment when the page has
  // "nothing to show yet" and falls through to the sign-in form: while the
  // wishlist loads we show a loading state, and if it cannot be loaded we say so.
  const [shareToken, setShareToken] = useState<string | null>(() =>
    new URLSearchParams(window.location.search).get('share'),
  );
  const [sharedWishlist, setSharedWishlist] = useState<any | null>(null);
  const [sharedError, setSharedError] = useState<Error | null>(null);
  const [shareAttempt, setShareAttempt] = useState(0);
  const [isLoading, setIsLoading] = useState(true);
  const [isResetPasswordMode, setIsResetPasswordMode] = useState(false);

  useEffect(() => {
    // Check for existing session and password reset mode
    const checkSession = async () => {
      // Check if we're in password reset mode immediately, before any async calls
      const hash = window.location.hash;
      if (hash) {
        const hashParams = new URLSearchParams(hash.substring(1));
        const type = hashParams.get('type');

        if (type === 'recovery') {
          setIsResetPasswordMode(true);
          setIsLoading(false);
          return;
        }
      }

      const { data: { session } } = await supabase.auth.getSession();

      setSession(session);
      setIsLoading(false);
    };

    const {
      data: { subscription },
    } = supabase.auth.onAuthStateChange((_event, session) => {
      setSession(session);
      setIsLoading(false);
    });

    checkSession();

    return () => subscription.unsubscribe();
  }, []);

  useEffect(() => {
    if (!shareToken) return;
    let cancelled = false;
    setSharedError(null);
    getSharedWishlist(shareToken)
      .then((data) => {
        if (!cancelled) setSharedWishlist(data);
      })
      .catch((error) => {
        console.error('Error loading shared wishlist:', error);
        if (!cancelled) setSharedError(error);
      });
    return () => {
      cancelled = true;
    };
  }, [shareToken, shareAttempt]);

  // Leave the share link: drop it from the URL and show the normal pages.
  const leaveSharedWishlist = () => {
    setShareToken(null);
    setSharedWishlist(null);
    setSharedError(null);
    window.history.replaceState({}, document.title, window.location.pathname);
  };

  const handleResetPasswordSuccess = async () => {
    toast.success('Password reset successfully!');
    setIsResetPasswordMode(false);

    // Clear the hash from URL
    window.history.replaceState({}, document.title, window.location.pathname);

    // Get the new session after password reset
    const { data: { session } } = await supabase.auth.getSession();
    setSession(session);
  };

  const handleResetPasswordCancel = () => {
    setIsResetPasswordMode(false);
    // Clear the hash from URL
    window.history.replaceState({}, document.title, window.location.pathname);
  };

  if (isLoading) {
    return (
      <div className="flex items-center justify-center min-h-screen">
        {shareToken ? 'Loading wishlist...' : 'Loading...'}
      </div>
    );
  }

  // Show password reset page if in reset mode
  if (isResetPasswordMode) {
    return (
      <>
        <ResetPassword onSuccess={handleResetPasswordSuccess} onCancel={handleResetPasswordCancel} />
        <Toaster />
      </>
    );
  }

  // A share link takes over the page until the visitor leaves it.
  if (shareToken) {
    if (sharedWishlist) {
      const isOwner = session?.user?.id === sharedWishlist.user_id;
      return (
        <div className="min-h-screen bg-gray-100">
          <div className="container mx-auto p-4">
            <WishlistView
              wishlist={sharedWishlist}
              accessToken={session?.access_token}
              isOwner={isOwner}
              onBack={leaveSharedWishlist}
              onUpdate={setSharedWishlist}
              onDelete={leaveSharedWishlist}
            />
          </div>
          <Toaster />
        </div>
      );
    }

    if (sharedError) {
      const notFound = sharedError instanceof ApiError && sharedError.status === 404;
      return (
        <div className="min-h-screen bg-gray-100 flex items-center justify-center p-4">
          <Card className="w-full max-w-md">
            <CardHeader>
              <CardTitle>Wishlist unavailable</CardTitle>
              <CardDescription>
                {notFound
                  ? 'This link does not match a wishlist. It may have been deleted, or the link may be incomplete.'
                  : sharedError instanceof ApiError
                    ? sharedError.message
                    : 'This wishlist could not be loaded. Please check your connection and try again.'}
              </CardDescription>
            </CardHeader>
            <CardContent className="flex gap-2">
              {!notFound && (
                <Button onClick={() => setShareAttempt((n) => n + 1)}>Try again</Button>
              )}
              <Button variant="outline" onClick={leaveSharedWishlist}>
                {session ? 'Go to my wishlists' : 'Go to sign in'}
              </Button>
            </CardContent>
          </Card>
        </div>
      );
    }

    return (
      <div className="flex items-center justify-center min-h-screen">
        Loading wishlist...
      </div>
    );
  }

  if (!session) {
    return (
      <>
        <AuthForm
          onAuthSuccess={() => {
            supabase.auth.getSession().then(({ data: { session } }) => {
              setSession(session);
            });
          }}
        />
        <Toaster />
      </>
    );
  }

  return (
    <div className="min-h-screen bg-gray-100">
      <div className="container mx-auto p-4">
        <WishlistDashboard
          accessToken={session.access_token}
          userName={session.user.user_metadata.full_name || session.user.email || 'User'}
          userId={session.user.id}
          onLogout={() => supabase.auth.signOut()}
        />
        <Toaster />
      </div>
    </div>
  );
};

export default App;
