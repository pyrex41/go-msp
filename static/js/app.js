// Medicare Status Portal - Verification JavaScript Application
console.log('Medicare Status Portal JavaScript loaded successfully');

// Global state management
const AppState = {
    token: null,
    sessionKey: null,
    sessionExpiry: null,
    autoRefreshInterval: null,
    sessionCountdownInterval: null,
    refreshCountdownInterval: null
};

// DOM Ready Handler
document.addEventListener('DOMContentLoaded', function() {
    console.log('DOM is ready');
    
    // Initialize the application
    init();
});

// Application initialization
function init() {
    // Extract token from URL if present
    const token = getTokenFromUrl();
    if (token) {
        AppState.token = token;
        displayToken(token);
    } else {
        // Show test mode if no token and in dev mode
        checkTestMode();
    }
    
    // Check for existing session
    checkExistingSession();
    
    // Set up event listeners and validation
    setupEventListeners();
    setupFormValidation();
    
    // Set max date for date of birth input (today)
    const dobInput = document.getElementById('date-of-birth');
    if (dobInput) {
        const today = new Date().toISOString().split('T')[0];
        dobInput.max = today;
    }
    
    console.log('Application initialized');
}

// Check if test mode should be shown
async function checkTestMode() {
    // Simply show test mode section if it exists (we're in dev mode)
    const testSection = document.getElementById('test-mode');
    if (testSection) {
        testSection.style.display = 'block';
        console.log('Test mode enabled');
    }
}

// Set up event listeners
function setupEventListeners() {
    // Verification form submission
    const verificationForm = document.getElementById('verification-form');
    if (verificationForm) {
        verificationForm.addEventListener('submit', submitVerification);
    }
    
    // Test token form submission
    const testTokenForm = document.getElementById('test-token-form');
    if (testTokenForm) {
        testTokenForm.addEventListener('submit', generateTestToken);
    }
    
    // Use generated token button
    const useTokenButton = document.getElementById('use-token-button');
    if (useTokenButton) {
        useTokenButton.addEventListener('click', useGeneratedToken);
    }
    
    // Save to HubSpot button
    const saveToHubSpotButton = document.getElementById('save-to-hubspot-button');
    if (saveToHubSpotButton) {
        saveToHubSpotButton.addEventListener('click', saveTokenToHubSpot);
    }
    
    // Navigation smooth scrolling
    const navLinks = document.querySelectorAll('.nav-menu a[href^="#"]');
    navLinks.forEach(link => {
        link.addEventListener('click', function(e) {
            e.preventDefault();
            const targetId = this.getAttribute('href');
            const targetElement = document.querySelector(targetId);
            if (targetElement) {
                targetElement.scrollIntoView({ behavior: 'smooth' });
            }
        });
    });
    
    console.log('Event listeners setup complete');
}

// Form validation setup
function setupFormValidation() {
    const zipCodeInput = document.getElementById('zip-code');
    const dateOfBirthInput = document.getElementById('date-of-birth');
    
    if (zipCodeInput) {
        zipCodeInput.addEventListener('input', validateZipCodeInput);
        zipCodeInput.addEventListener('blur', validateZipCodeInput);
    }
    
    if (dateOfBirthInput) {
        dateOfBirthInput.addEventListener('change', validateDateOfBirth);
    }
    
    console.log('Form validation setup complete');
}

// ===== TOKEN AND URL HANDLING =====

// Extract token from URL query parameter
function getTokenFromUrl() {
    const urlParams = new URLSearchParams(window.location.search);
    const token = urlParams.get('token');
    
    if (token) {
        console.log('Token found in URL:', token.substring(0, 20) + '...');
        return token;
    }
    
    return null;
}

// Display token in the UI
function displayToken(token) {
    const tokenDisplay = document.getElementById('token-display');
    const tokenValue = document.getElementById('token-value');
    
    if (tokenDisplay && tokenValue) {
        tokenValue.textContent = token;
        tokenDisplay.style.display = 'block';
    }
}

// ===== SESSION MANAGEMENT =====

// Check for existing session in localStorage
function checkExistingSession() {
    const sessionKey = localStorage.getItem('medicareStatusSessionKey');
    const sessionExpiry = localStorage.getItem('medicareStatusSessionExpiry');
    
    if (sessionKey && sessionExpiry) {
        const expiryTime = new Date(sessionExpiry);
        const now = new Date();
        
        if (expiryTime > now) {
            // Session is still valid
            AppState.sessionKey = sessionKey;
            AppState.sessionExpiry = expiryTime;
            showStatusSection();
            startSessionManagement();
            fetchStatus();
        } else {
            // Session expired, clean up
            clearSession();
        }
    }
}

// Clear session data
function clearSession() {
    localStorage.removeItem('medicareStatusSessionKey');
    localStorage.removeItem('medicareStatusSessionExpiry');
    AppState.sessionKey = null;
    AppState.sessionExpiry = null;
    
    // Clear intervals
    if (AppState.autoRefreshInterval) {
        clearInterval(AppState.autoRefreshInterval);
        AppState.autoRefreshInterval = null;
    }
    if (AppState.sessionCountdownInterval) {
        clearInterval(AppState.sessionCountdownInterval);
        AppState.sessionCountdownInterval = null;
    }
    if (AppState.refreshCountdownInterval) {
        clearInterval(AppState.refreshCountdownInterval);
        AppState.refreshCountdownInterval = null;
    }
    
    // Hide status section
    hideStatusSection();
}

// ===== FORM SUBMISSION =====

// Handle verification form submission
async function submitVerification(event) {
    event.preventDefault();
    
    if (!AppState.token) {
        showError('No verification token found. Please access this page from a valid verification link.');
        return;
    }
    
    const formData = new FormData(event.target);
    const verificationData = {
        token: AppState.token,
        zipCode: formData.get('zipCode'),
        dob: formData.get('dateOfBirth')  // API expects 'dob' not 'dateOfBirth'
    };
    
    console.log('Verification form submitted with data:', verificationData);
    
    // Show loading state
    showLoadingState();
    clearError();
    
    try {
        const response = await fetch('/api/verify', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json'
            },
            body: JSON.stringify(verificationData)
        });
        
        const result = await response.json();
        
        if (response.ok && result.sessionKey) {
            // Store session data
            AppState.sessionKey = result.sessionKey;
            AppState.sessionExpiry = new Date(Date.now() + 15 * 60 * 1000); // 15 minutes from now
            
            localStorage.setItem('medicareStatusSessionKey', AppState.sessionKey);
            localStorage.setItem('medicareStatusSessionExpiry', AppState.sessionExpiry.toISOString());
            
            // Show success and switch to status view
            showSuccess('Identity verified successfully! Loading your Medicare status...');
            setTimeout(() => {
                showStatusSection();
                startSessionManagement();
                fetchStatus();
            }, 1500);
            
        } else {
            // Handle verification errors
            const errorMessage = result.error || 'Verification failed. Please check your information and try again.';
            showError(errorMessage);
        }
        
    } catch (error) {
        console.error('Verification error:', error);
        showError('Unable to connect to verification service. Please try again later.');
    } finally {
        hideLoadingState();
    }
}

// ===== STATUS FETCHING =====

// Fetch status with session key
async function fetchStatus() {
    if (!AppState.sessionKey) {
        showError('No active session found. Please verify your identity first.');
        return;
    }
    
    try {
        showStatusLoading(true);
        
        const response = await fetch('/api/status', {
            method: 'GET',
            headers: {
                'Authorization': `Bearer ${AppState.sessionKey}`,
                'Content-Type': 'application/json'
            }
        });
        
        if (response.ok) {
            const statusData = await response.json();
            renderStatusHistory(statusData);
        } else if (response.status === 401) {
            // Session expired
            showError('Your session has expired. Please verify your identity again.');
            clearSession();
        } else {
            const errorData = await response.json();
            showError(errorData.error || 'Failed to load status information.');
        }
        
    } catch (error) {
        console.error('Status fetch error:', error);
        showError('Unable to connect to status service. Please try again later.');
    } finally {
        showStatusLoading(false);
    }
}

// Render status history in the table
function renderStatusHistory(data) {
    const statusTableBody = document.getElementById('status-table-body');
    const statusTableContainer = document.getElementById('status-table-container');
    const noStatusMessage = document.getElementById('no-status-message');
    
    if (!statusTableBody) return;
    
    // Clear existing content
    statusTableBody.innerHTML = '';
    
    if (!data.statusHistory || data.statusHistory.length === 0) {
        // Show no status message
        statusTableContainer.style.display = 'none';
        noStatusMessage.style.display = 'block';
        return;
    }
    
    // Show table and populate with data
    statusTableContainer.style.display = 'block';
    noStatusMessage.style.display = 'none';
    
    data.statusHistory.forEach(entry => {
        const row = document.createElement('tr');
        
        // Format date - handle timestamp properly
        let date = 'Today';
        if (entry.timestamp) {
            const dateObj = new Date(entry.timestamp * 1000);
            if (!isNaN(dateObj.getTime())) {
                date = dateObj.toLocaleDateString('en-US', {
                    year: 'numeric',
                    month: 'short',
                    day: 'numeric'
                });
            }
        }
        
        // Parse status and plan type from combined field
        let status = entry.status || '';
        let planType = '';
        
        if (status.includes('|')) {
            const parts = status.split('|');
            status = parts[0].trim();
            planType = parts[1].trim();
        }
        
        // Create status badge
        const statusClass = status.toLowerCase().replace(/\s+/g, '-').replace(/[^\w-]/g, '');
        const statusBadge = status ? `<span class="status-badge ${statusClass}">${status}</span>` : '';
        
        // Format plan information - clean up the plan type display
        let planDisplay = '';
        if (planType) {
            // Remove redundant "Supplemental Plan Type - " prefix if present
            planDisplay = planType.replace('Supplemental Plan Type - ', 'Plan ');
        }
        const planInfo = planDisplay ? 
            `<div class="plan-info">${planDisplay}</div>` :
            '<span class="text-muted">No plan selected</span>';
        
        // Details column - could be populated with additional info
        const details = '';
        
        row.innerHTML = `
            <td><span class="date-formatted">${date}</span></td>
            <td>${statusBadge}</td>
            <td>${planInfo}</td>
            <td>${details}</td>
        `;
        
        statusTableBody.appendChild(row);
    });
}

// ===== SESSION COUNTDOWN AND AUTO-REFRESH =====

// Start session management (timers and auto-refresh)
function startSessionManagement() {
    // Start session countdown
    startSessionCountdown();
    
    // Start auto-refresh (every 30 seconds)
    startAutoRefresh();
    
    // Start refresh countdown
    startRefreshCountdown();
}

// Start session countdown timer
function startSessionCountdown() {
    if (AppState.sessionCountdownInterval) {
        clearInterval(AppState.sessionCountdownInterval);
    }
    
    AppState.sessionCountdownInterval = setInterval(() => {
        const now = new Date();
        const timeLeft = AppState.sessionExpiry - now;
        
        if (timeLeft <= 0) {
            // Session expired
            clearSession();
            showError('Your session has expired. Please verify your identity again.');
            return;
        }
        
        // Update countdown display
        const minutes = Math.floor(timeLeft / 60000);
        const seconds = Math.floor((timeLeft % 60000) / 1000);
        const countdownText = `${minutes}:${seconds.toString().padStart(2, '0')}`;
        
        const sessionCountdown = document.getElementById('session-countdown');
        if (sessionCountdown) {
            sessionCountdown.textContent = countdownText;
            
            // Add warning classes
            if (timeLeft < 300000) { // < 5 minutes
                sessionCountdown.className = 'session-countdown danger';
            } else if (timeLeft < 600000) { // < 10 minutes
                sessionCountdown.className = 'session-countdown warning';
            } else {
                sessionCountdown.className = 'session-countdown';
            }
        }
    }, 1000);
}

// Start auto-refresh timer
function startAutoRefresh() {
    if (AppState.autoRefreshInterval) {
        clearInterval(AppState.autoRefreshInterval);
    }
    
    AppState.autoRefreshInterval = setInterval(() => {
        if (AppState.sessionKey) {
            fetchStatus();
        }
    }, 30000); // 30 seconds
}

// Start refresh countdown timer
function startRefreshCountdown() {
    if (AppState.refreshCountdownInterval) {
        clearInterval(AppState.refreshCountdownInterval);
    }
    
    let secondsLeft = 30;
    
    AppState.refreshCountdownInterval = setInterval(() => {
        secondsLeft--;
        
        const refreshCountdown = document.getElementById('refresh-countdown');
        if (refreshCountdown) {
            refreshCountdown.textContent = `${secondsLeft}s`;
        }
        
        if (secondsLeft <= 0) {
            secondsLeft = 30; // Reset counter
        }
    }, 1000);
}

// ===== UI STATE MANAGEMENT =====

// Show status section and hide verification
function showStatusSection() {
    const verificationSection = document.getElementById('verification');
    const statusSection = document.getElementById('status-section');
    
    if (verificationSection) {
        verificationSection.style.display = 'none';
    }
    if (statusSection) {
        statusSection.style.display = 'block';
        statusSection.scrollIntoView({ behavior: 'smooth' });
    }
}

// Hide status section and show verification
function hideStatusSection() {
    const verificationSection = document.getElementById('verification');
    const statusSection = document.getElementById('status-section');
    
    if (verificationSection) {
        verificationSection.style.display = 'block';
    }
    if (statusSection) {
        statusSection.style.display = 'none';
    }
}

// Show/hide status loading spinner
function showStatusLoading(show) {
    const statusLoading = document.getElementById('status-loading');
    const statusTableContainer = document.getElementById('status-table-container');
    const noStatusMessage = document.getElementById('no-status-message');
    
    if (show) {
        if (statusLoading) statusLoading.style.display = 'block';
        if (statusTableContainer) statusTableContainer.style.display = 'none';
        if (noStatusMessage) noStatusMessage.style.display = 'none';
    } else {
        if (statusLoading) statusLoading.style.display = 'none';
    }
}

// ===== FORM VALIDATION =====

// Validate ZIP code input
function validateZipCodeInput(e) {
    const zipCode = e.target.value.trim();
    const zipRegex = /^\d{5}$/;
    
    if (zipCode && !zipRegex.test(zipCode)) {
        showFieldError(e.target, 'Please enter a valid 5-digit ZIP code');
        return false;
    } else {
        clearFieldError(e.target);
        return true;
    }
}

// Validate date of birth
function validateDateOfBirth(e) {
    const dateValue = e.target.value;
    
    if (!dateValue) {
        showFieldError(e.target, 'Date of birth is required');
        return false;
    }
    
    const birthDate = new Date(dateValue);
    const today = new Date();
    
    if (birthDate >= today) {
        showFieldError(e.target, 'Date of birth must be in the past');
        return false;
    }
    
    clearFieldError(e.target);
    return true;
}

// Show field error
function showFieldError(field, message) {
    clearFieldError(field);
    
    const errorElement = document.createElement('div');
    errorElement.className = 'field-error';
    errorElement.textContent = message;
    
    field.parentNode.appendChild(errorElement);
    field.classList.add('error');
}

// Clear field error
function clearFieldError(field) {
    const errorElement = field.parentNode.querySelector('.field-error');
    if (errorElement) {
        errorElement.remove();
    }
    field.classList.remove('error');
    field.classList.remove('success');
}

// ===== LOADING STATES =====

// Show loading state on verify button
function showLoadingState() {
    const verifyButton = document.getElementById('verify-button');
    const buttonText = verifyButton?.querySelector('.button-text');
    const loadingSpinner = verifyButton?.querySelector('.loading-spinner');
    
    if (verifyButton && buttonText && loadingSpinner) {
        verifyButton.disabled = true;
        verifyButton.classList.add('loading');
        buttonText.textContent = 'Verifying...';
        loadingSpinner.style.display = 'inline-block';
    }
}

// Hide loading state on verify button
function hideLoadingState() {
    const verifyButton = document.getElementById('verify-button');
    const buttonText = verifyButton?.querySelector('.button-text');
    const loadingSpinner = verifyButton?.querySelector('.loading-spinner');
    
    if (verifyButton && buttonText && loadingSpinner) {
        verifyButton.disabled = false;
        verifyButton.classList.remove('loading');
        buttonText.textContent = 'Verify Identity';
        loadingSpinner.style.display = 'none';
    }
}

// ===== ERROR AND SUCCESS MESSAGING =====

// Show error message
function showError(message) {
    showAlert(message, 'error');
}

// Show success message
function showSuccess(message) {
    showAlert(message, 'success');
}

// Show warning message
function showWarning(message) {
    showAlert(message, 'warning');
}

// Clear all error messages
function clearError() {
    const errorContainer = document.getElementById('error-container');
    if (errorContainer) {
        errorContainer.innerHTML = '';
        errorContainer.style.display = 'none';
    }
}

// Generic alert display
function showAlert(message, type) {
    const errorContainer = document.getElementById('error-container');
    if (!errorContainer) return;
    
    // Clear existing alerts
    errorContainer.innerHTML = '';
    
    const alertElement = document.createElement('div');
    alertElement.className = `alert alert-${type}`;
    
    const messageSpan = document.createElement('span');
    messageSpan.textContent = message;
    
    const dismissButton = document.createElement('button');
    dismissButton.className = 'alert-dismiss';
    dismissButton.innerHTML = '×';
    dismissButton.onclick = () => {
        errorContainer.style.display = 'none';
        alertElement.remove();
    };
    
    alertElement.appendChild(messageSpan);
    alertElement.appendChild(dismissButton);
    errorContainer.appendChild(alertElement);
    errorContainer.style.display = 'block';
    
    // Auto-dismiss after 8 seconds for non-error messages
    if (type !== 'error') {
        setTimeout(() => {
            if (alertElement.parentNode) {
                errorContainer.style.display = 'none';
                alertElement.remove();
            }
        }, 8000);
    }
}

// ===== TEST MODE FUNCTIONS =====

// Generate test token
async function generateTestToken(event) {
    event.preventDefault();
    
    const emailInput = document.getElementById('test-email');
    const button = document.getElementById('generate-token-button');
    const buttonText = button.querySelector('.button-text');
    const spinner = button.querySelector('.loading-spinner');
    
    // Show loading state
    button.disabled = true;
    buttonText.style.display = 'none';
    spinner.style.display = 'block';
    
    try {
        const response = await fetch('/api/test/generate-token', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json'
            },
            body: JSON.stringify({
                email: emailInput.value
            })
        });
        
        const data = await response.json();
        
        if (!response.ok) {
            throw new Error(data.message || 'Failed to generate token');
        }
        
        // Store the generated token and other data
        AppState.generatedToken = data.token;
        AppState.generatedTokenURL = data.url;
        AppState.generatedContactID = data.contactId;
        AppState.generatedEmail = emailInput.value;
        
        // Display the token and URL
        const tokenDisplay = document.getElementById('generated-token-display');
        const tokenUrl = document.getElementById('token-url');
        
        tokenUrl.textContent = data.url;
        tokenDisplay.style.display = 'block';
        
        // Update button visibility based on whether it's already saved
        const saveButton = document.getElementById('save-to-hubspot-button');
        if (saveButton) {
            if (data.linkSavedToHubSpot) {
                saveButton.innerHTML = '<span class="button-text">✓ Saved to HubSpot</span>';
                saveButton.disabled = true;
                saveButton.classList.add('success');
            } else {
                saveButton.innerHTML = '<span class="button-text">Save Token to HubSpot</span><div class="loading-spinner" style="display: none;"></div>';
                saveButton.disabled = false;
                saveButton.classList.remove('success');
            }
        }
        
        // Show success message with HubSpot update status
        if (data.linkSavedToHubSpot) {
            showAlert('Token generated and link saved to HubSpot plan_status_link field!', 'success');
        } else {
            showAlert('Token generated successfully! Click "Save Token to HubSpot" to update the contact.', 'info');
        }
        
    } catch (error) {
        console.error('Token generation error:', error);
        showError(error.message || 'Failed to generate token');
    } finally {
        // Reset button state
        button.disabled = false;
        buttonText.style.display = 'inline';
        spinner.style.display = 'none';
    }
}

// Use the generated token
function useGeneratedToken() {
    if (AppState.generatedToken) {
        AppState.token = AppState.generatedToken;
        displayToken(AppState.generatedToken);
        
        // Hide test mode section
        const testSection = document.getElementById('test-mode');
        if (testSection) {
            testSection.style.display = 'none';
        }
        
        // Scroll to verification form
        const verificationSection = document.getElementById('verification');
        if (verificationSection) {
            verificationSection.scrollIntoView({ behavior: 'smooth' });
        }
        
        showAlert('Token loaded. Please enter your ZIP code and date of birth to verify.', 'info');
    }
}

// Save token to HubSpot
async function saveTokenToHubSpot() {
    if (!AppState.generatedTokenURL || !AppState.generatedContactID) {
        showError('No token URL to save. Please generate a token first.');
        return;
    }
    
    const button = document.getElementById('save-to-hubspot-button');
    const buttonText = button.querySelector('.button-text');
    const spinner = button.querySelector('.loading-spinner');
    
    // Show loading state
    button.disabled = true;
    buttonText.style.display = 'none';
    spinner.style.display = 'block';
    
    try {
        // Call the save endpoint
        const response = await fetch('/api/test/save-link', {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json'
            },
            body: JSON.stringify({
                contactId: AppState.generatedContactID,
                url: AppState.generatedTokenURL
            })
        });
        
        const data = await response.json();
        
        if (!response.ok) {
            throw new Error(data.message || 'Failed to save to HubSpot');
        }
        
        // Update button to show success
        buttonText.textContent = '✓ Saved to HubSpot';
        buttonText.style.display = 'inline';
        spinner.style.display = 'none';
        button.classList.add('success');
        
        showAlert('Token link successfully saved to HubSpot plan_status_link field!', 'success');
        
    } catch (error) {
        console.error('Save to HubSpot error:', error);
        showError(error.message || 'Failed to save to HubSpot');
        
        // Reset button state
        button.disabled = false;
        buttonText.style.display = 'inline';
        spinner.style.display = 'none';
    }
}

// Export for potential use in other scripts or debugging
window.MedicareStatusPortal = {
    getTokenFromUrl,
    submitVerification,
    fetchStatus,
    clearSession,
    showError,
    showSuccess,
    AppState: AppState // For debugging only
};